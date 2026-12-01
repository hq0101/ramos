package remote

import (
	"context"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/cockroachdb/errors"
)

type transferEntry struct {
	local, remote string
	info          os.FileInfo
}

// Plan before writing: reject links/special files and unsafe local names without
// creating a partially accepted tree. Both traversal depth and entry count are bounded.
func planTransfer(ctx context.Context, client fileClient, upload bool, local, remote string) ([]transferEntry, int64, error) {
	if !upload && !safeLocalTransferName(filepath.Base(local)) {
		return nil, 0, errors.New("The target file name cannot be saved safely on this computer")
	}
	var entries []transferEntry
	var total int64
	var walk func(string, string, int) error
	walk = func(l, r string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if depth > 64 || len(entries) >= 10000 {
			return errors.New("The folder exceeds 64 levels or 10000 entries; transfer it in batches")
		}
		var info os.FileInfo
		var err error
		if upload {
			info, err = os.Lstat(l)
		} else {
			info, err = client.Lstat(r)
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() && !info.Mode().IsRegular() {
			return errors.New("Symbolic links and special files are not transferred: " + info.Name())
		}
		entries = append(entries, transferEntry{l, r, info})
		if !info.IsDir() {
			total += info.Size()
			return nil
		}
		var children []os.FileInfo
		if upload {
			dir, e := os.Open(l)
			if e != nil {
				return e
			}
			children, err = dir.Readdir(10001)
			dir.Close()
			if errors.Is(err, io.EOF) {
				err = nil
			}
		} else {
			children, err = client.ReadDirContext(ctx, r)
		}
		if err != nil {
			return err
		}
		if len(children) > 10000 {
			return errors.New("The folder has too many entries; transfer it in batches")
		}
		for _, child := range children {
			name := child.Name()
			if !validFileName(name) || !filepath.IsLocal(name) || (!upload && !safeLocalTransferName(name)) {
				return errors.New("The file name cannot be saved safely on the target system: " + name)
			}
			if err = walk(filepath.Join(l, name), path.Join(r, name), depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	err := walk(local, remote, 0)
	return entries, total, err
}

func (f *Files) copyTree(ctx context.Context, client fileClient, j *transferJob, local, remotePath string) (err error) {
	upload := j.info.Direction == "upload"
	created := []transferEntry{}
	defer func() {
		uncertain := errors.Is(err, errFTPCommitUncertain)
		clean := !errors.Is(err, errFTPTemporaryCleanup) && !uncertain
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil && len(created) > 0 {
			clean = f.cleanupTransfer(upload, created) && clean
		}
		j.mu.Lock()
		j.info.CanRetry = err != nil && clean
		j.mu.Unlock()
		if !clean {
			if uncertain {
				err = errors.Join(errFTPCommitUncertain, err)
			} else {
				err = errors.New("The transfer did not complete and some newly created files could not be cleaned up. Check the target directory and start the transfer again; " + err.Error())
			}
		}
	}()
	plan, total, err := planTransfer(ctx, client, upload, local, remotePath)
	if err != nil {
		return err
	}
	j.mu.Lock()
	j.info.Total = total
	for _, e := range plan {
		if !e.info.IsDir() {
			j.info.Files++
		}
	}
	j.mu.Unlock()
	buffer := make([]byte, 64*1024)
	for _, e := range plan {
		if err = ctx.Err(); err != nil {
			return err
		}
		if e.info.IsDir() {
			// Mkdir is exclusive: never merge into or remove an existing directory.
			if upload {
				err = client.Mkdir(e.remote)
			} else {
				err = os.Mkdir(e.local, 0755)
			}
			if err != nil {
				return err
			}
			created = append(created, e)
			continue
		}
		var source io.ReadCloser
		var target io.WriteCloser
		if upload {
			var file *os.File
			file, err = os.Open(e.local)
			if err == nil {
				var info os.FileInfo
				info, err = file.Stat()
				if err == nil && (!info.Mode().IsRegular() || !os.SameFile(e.info, info)) {
					err = errors.New("The source file changed during the transfer")
				}
				if err != nil {
					file.Close()
				} else {
					source = file
				}
			}
		} else {
			var info os.FileInfo
			info, err = client.Lstat(e.remote)
			if err == nil && !info.Mode().IsRegular() {
				err = errors.New("The source file type has changed")
			}
			if err == nil {
				source, err = client.Open(e.remote)
			}
		}
		if err != nil {
			return err
		}
		if upload {
			target, err = client.OpenFile(e.remote, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
		} else {
			target, err = os.OpenFile(e.local, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		}
		if err != nil {
			source.Close()
			return err
		}
		// FTP uploads stage into a unique temporary file. It owns its cleanup,
		// and a failed commit must never remove a competing destination file.
		_, stagedUpload := target.(*ftpUpload)
		if !stagedUpload {
			created = append(created, e)
		}
		err = copyTransferFile(ctx, source, target, e.info.Size(), buffer, j)
		source.Close()
		if stagedUpload && err != nil {
			target.(*ftpUpload).Abort(err)
		}
		closeErr := target.Close()
		if stagedUpload && target.(*ftpUpload).committed {
			created = append(created, e)
		}
		if closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		if err != nil {
			return err
		}
		j.mu.Lock()
		j.info.CompletedFiles++
		j.mu.Unlock()
	}
	return nil
}

func copyTransferFile(ctx context.Context, source io.Reader, target io.Writer, size int64, buffer []byte, j *transferJob) error {
	// Read at most the planned size plus one byte to detect a changed source.
	reader := io.LimitReader(source, size+1)
	var copied int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := reader.Read(buffer)
		if n > 0 {
			if copied+int64(n) > size {
				return errors.New("The source file size changed during the transfer")
			}
			written, err := target.Write(buffer[:n])
			copied += int64(written)
			j.mu.Lock()
			j.info.Bytes += int64(written)
			j.mu.Unlock()
			if err != nil {
				return err
			}
			if written != n {
				return io.ErrShortWrite
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				return readErr
			}
			if copied != size {
				return errors.New("The source file size changed during the transfer")
			}
			return nil
		}
	}
}

func (f *Files) cleanupTransfer(upload bool, created []transferEntry) bool {
	var client fileClient
	if upload {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var err error
		client, err = f.transferClient(ctx)
		if err != nil {
			return false
		}
		defer client.Close()
		stop := context.AfterFunc(ctx, func() { client.Close() })
		defer stop()
	}
	ok := true
	for i := len(created) - 1; i >= 0; i-- {
		e := created[i]
		var err error
		if !upload {
			err = os.Remove(e.local)
		} else if e.info.IsDir() {
			err = client.RemoveDirectory(e.remote)
		} else {
			err = client.Remove(e.remote)
		}
		if err != nil && !os.IsNotExist(err) {
			ok = false
		}
	}
	return ok
}

func overlappingRemotePaths(a, b string) bool {
	a, b = path.Clean(a), path.Clean(b)
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func (f *Files) RetryTransfer(id string) (Transfer, error) {
	f.mu.Lock()
	j := f.jobs[id]
	f.mu.Unlock()
	if j == nil {
		return Transfer{}, errors.New("The transfer record has expired; select the files again")
	}
	j.mu.Lock()
	v := j.info
	j.mu.Unlock()
	if (v.State != "failed" && v.State != "cancelled") || !v.CanRetry {
		return Transfer{}, errors.New("This job cannot be retried directly; check the target directory and transfer again")
	}
	return f.StartTransfer(v.Direction, v.Local, v.Remote)
}

func (s *Service) RetryTransfer(id, jobID string) (Transfer, error) {
	f, err := s.file(id)
	if err != nil {
		return Transfer{}, err
	}
	return f.RetryTransfer(jobID)
}

func safeLocalTransferName(name string) bool {
	return validFileName(name) && filepath.IsLocal(name) && (runtime.GOOS != "windows" || (!strings.ContainsAny(name, "<>:\"|?*") && strings.TrimRight(name, ". ") == name))
}
