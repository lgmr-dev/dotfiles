package installer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func readDebianArchive(ctx context.Context, file *os.File, decoder string, readTar func(io.Reader) error) error {
	return readNativeTar(ctx, file, decoder, []string{"--fsys-tarfile", "-"}, readTar)
}

func readNativeTar(ctx context.Context, file *os.File, decoder string, arguments []string, readTar func(io.Reader) error) error {
	if !filepath.IsAbs(decoder) || filepath.Clean(decoder) != decoder || strings.ContainsAny(decoder, "\x00\r\n") {
		return errors.New("native archive requires an absolute decoder path")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, decoder, arguments...)
	command.Stdin = file
	command.Dir = filepath.Dir(file.Name())
	command.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "HOME=" + command.Dir, "TMPDIR=" + command.Dir}
	command.WaitDelay = 2 * time.Second
	var diagnostic boundedCommandOutput
	command.Stderr = &diagnostic
	stream, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return errors.Join(err, stream.Close())
	}
	readErr := readTar(stream)
	if readErr != nil {
		cancel()
	}
	closeErr := stream.Close()
	waitErr := command.Wait()
	if waitErr != nil {
		waitErr = fmt.Errorf("decode verified native archive: %w%s", waitErr, nativeDiagnostic(diagnostic.data.Bytes()))
	}
	return errors.Join(readErr, closeErr, waitErr)
}
