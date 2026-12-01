package remote

import (
	"context"
	"github.com/cockroachdb/errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

func validFileName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00\r\n")
}
func validateOperation(action, dir, name, target string, local bool) error {
	if !validFileName(name) || (action == "rename" && !validFileName(target)) {
		return errors.New("The name must not be empty or contain path separators")
	}
	if (local && !filepath.IsAbs(dir)) || (!local && !path.IsAbs(dir)) {
		return errors.New("The directory must be an absolute path")
	}
	if action != "mkdir" && action != "rename" && action != "delete" {
		return errors.New("Unsupported file operation")
	}
	return nil
}
func LocalFileOperation(action, dir, name, target string) error {
	if err := validateOperation(action, dir, name, target, true); err != nil {
		return err
	}
	source := filepath.Join(dir, name)
	switch action {
	case "mkdir":
		return os.Mkdir(source, 0755)
	case "rename":
		destination := filepath.Join(dir, target)
		if _, err := os.Lstat(destination); !os.IsNotExist(err) {
			if err != nil {
				return err
			}
			return errors.New("The target name already exists; use a different name")
		}
		return os.Rename(source, destination)
	case "delete":
		return os.Remove(source) // Deliberately refuses nonempty directories.
	}
	return nil
}
func (f *Files) Operation(action, dir, name, target string) error {
	if err := validateOperation(action, dir, name, target, false); err != nil {
		return err
	}
	var client fileClient = sftpFileClient{f.client}
	if f.ftp != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		client, err = f.ftp.open(ctx)
		if err != nil {
			return err
		}
		defer client.Close()
	}
	source := path.Join(dir, name)
	switch action {
	case "mkdir":
		return client.Mkdir(source)
	case "rename":
		destination := path.Join(dir, target)
		if _, err := client.Lstat(destination); !os.IsNotExist(err) {
			if err != nil {
				return err
			}
			return errors.New("The target name already exists; use a different name")
		}
		return client.Rename(source, destination)
	case "delete":
		info, err := client.Lstat(source)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return client.RemoveDirectory(source)
		}
		return client.Remove(source)
	}
	return nil
}
