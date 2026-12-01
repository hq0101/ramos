package remote

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/pkg/sftp"
)

// fileClient is the common transfer surface; every transfer owns its transport.
// Browsing the shared SFTP subsystem keeps its existing lifecycle.
type fileClient interface {
	ReadDirContext(context.Context, string) ([]os.FileInfo, error)
	Lstat(string) (os.FileInfo, error)
	Open(string) (io.ReadCloser, error)
	OpenFile(string, int) (io.WriteCloser, error)
	Mkdir(string) error
	Rename(string, string) error
	Remove(string) error
	RemoveDirectory(string) error
	Close() error
}

type sftpFileClient struct{ *sftp.Client }

func (c sftpFileClient) Open(name string) (io.ReadCloser, error) { return c.Client.Open(name) }
func (c sftpFileClient) OpenFile(name string, flags int) (io.WriteCloser, error) {
	return c.Client.OpenFile(name, flags)
}

func (f *Files) transferClient(ctx context.Context) (fileClient, error) {
	if f.ftp != nil {
		return f.ftp.open(ctx)
	}
	openCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	c, err := openSFTPContext(openCtx, f.ssh)
	if err != nil {
		return nil, err
	}
	return sftpFileClient{c}, nil
}
