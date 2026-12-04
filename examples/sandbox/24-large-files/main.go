// Command large-files moves a big file into a sandbox and back out again, with
// progress, and checks that what came back is what went in.
//
//	go run ./examples/sandbox/24-large-files [size-in-MiB]
//
// You should see the upload and download progress, then the SHA-256 of both
// ends match. The default is 64 MiB; the same calls handle files up to 50 GiB.
// The bytes travel through DigitalOcean Spaces, in parts for an upload, so
// nothing is held in memory but the parts being sent.
//
// Needs DIGITALOCEAN_ACCESS_TOKEN. Set DIGITALOCEAN_API_URL to use another API
// address.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/digitalocean/godo/sandbox"
)

func main() {
	ctx := context.Background()

	mib := 64
	if len(os.Args) > 1 {
		n, err := strconv.Atoi(os.Args[1])
		if err != nil || n < 1 {
			panic("size must be a whole number of MiB")
		}
		mib = n
	}

	// 1. Make a local file of random bytes.
	src, err := os.CreateTemp("", "large-src-*")
	if err != nil {
		panic(err)
	}
	defer os.Remove(src.Name())
	defer src.Close()
	if _, err := io.CopyN(src, rand.Reader, int64(mib)<<20); err != nil {
		panic(err)
	}
	// Go back to the start of the file: Upload reads from the current position.
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		panic(err)
	}

	// 2. Make a client and a sandbox. The sandbox is deleted when main returns.
	c, err := sandbox.NewClient(nil)
	if err != nil {
		panic(err)
	}
	sb, err := c.Create(ctx, nil)
	if err != nil {
		panic(err)
	}
	defer sb.Kill(ctx)

	// 3. Upload it. An *os.File works as the source: parts are read straight
	// from the file, four at a time by default.
	up, err := sb.Files.Upload(ctx, "/workspace/large.bin", src, &sandbox.UploadOptions{
		OnProgress: func(done, total int64) { fmt.Printf("\rupload   : %d/%d MiB", done>>20, total>>20) },
	})
	if err != nil {
		panic(err)
	}
	fmt.Println("\nuploaded :", up.BytesWritten, "bytes, transfer", up.TransferID)

	// 4. Download it into a second file. In your own code, download to a
	// temporary name and rename it when Download succeeds, so a failure leaves
	// no half file.
	dst, err := os.CreateTemp("", "large-dst-*")
	if err != nil {
		panic(err)
	}
	defer os.Remove(dst.Name())
	defer dst.Close()
	down, err := sb.Files.Download(ctx, "/workspace/large.bin", dst, &sandbox.DownloadOptions{
		OnProgress: func(done, total int64) { fmt.Printf("\rdownload : %d/%d MiB", done>>20, total>>20) },
	})
	if err != nil {
		panic(err)
	}
	fmt.Println("\ndownloaded:", down.BytesWritten, "bytes, transfer", down.TransferID)

	// 5. Both ends agree.
	fmt.Println("sha256 up  :", up.SHA256)
	fmt.Println("sha256 down:", down.SHA256)
	if up.SHA256 != down.SHA256 {
		panic("the file changed on the way")
	}
	fmt.Println("match")
}
