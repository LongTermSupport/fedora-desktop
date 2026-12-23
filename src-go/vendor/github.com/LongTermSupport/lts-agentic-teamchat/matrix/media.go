package matrix

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// MaxMediaBytes is the most a downloaded media file may hold: 20 MiB. A caller of DownloadMedia
// gives it, or less, as the limit.
const MaxMediaBytes = 20 << 20

const mediaScheme = "mxc://"

// mediaLimit is a media download's time limit, in place of the member's 15 s per try.
const mediaLimit = time.Minute

// mediaPath is the authenticated download endpoint (Matrix 1.11): the server name and the media
// id.
const mediaPath = "/_matrix/client/v1/media/download/%s/%s"

const detailMediaURI = "the media URI is not mxc://<server>/<media id>"

const detailMediaTooLarge = "the media is over the size limit"

const detailMediaSize = "the media is not the size its event declared"

// The failure classes of a media download, beside the others.
var (
	ErrTooLarge     = &kindError{"too large", 7}
	ErrSizeMismatch = &kindError{"not the declared size", 7}
)

// ParseMXC is the server name and the media id of an `mxc://<server>/<media id>` URI. Each is one
// path segment as the package sends it (printable ASCII, 1 to 255 bytes), and neither is `.` or
// `..` or holds a space, a slash, a backslash, `?`, `#` or `%`; a URI that is not so is refused
// before any request (ErrInvalid).
func ParseMXC(uri string) (string, string, error) {
	rest, ok := strings.CutPrefix(uri, mediaScheme)
	if !ok {
		return "", "", invalid(detailMediaURI)
	}
	server, id, ok := strings.Cut(rest, "/")
	if !ok || !mediaSegment(server) || !mediaSegment(id) {
		return "", "", invalid(detailMediaURI)
	}
	return server, id, nil
}

func mediaSegment(s string) bool {
	return segmentOK(s, false) && s != "." && s != ".." && !strings.ContainsAny(s, "/?#% \\")
}

// Downloaded is what a media download wrote: its size in bytes and its SHA-256, in lower-case hex.
type Downloaded struct {
	Size   int64
	SHA256 string
}

// DownloadMedia streams the media server/mediaID into dst through the member's own token. It
// refuses a file over limit bytes, from a Content-Length before it reads a byte and again while
// it streams, which stops one byte past the limit (ErrTooLarge); and, when declared is not
// negative, a file whose size is not declared (ErrSizeMismatch). The SHA-256 is computed as the
// bytes pass. What dst already took when a failure comes is the caller's to discard. A failure
// of dst is returned as it is, wrapped; the others are *Error.
func (c *Client) DownloadMedia(ctx context.Context, server, mediaID string, dst io.Writer, limit, declared int64) (Downloaded, error) {
	path, err := pathf(mediaPath, server, mediaID)
	if err != nil {
		return Downloaded{}, err
	}
	cl := call{method: http.MethodGet, path: path, limit: mediaLimit}
	if c.authorize == nil {
		return Downloaded{}, cl.fail(ErrInvalid, 0, "", detailNoToken, false)
	}
	if err := ctx.Err(); err != nil {
		return Downloaded{}, cl.cancelled(err)
	}
	tryCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := c.timers.AfterFunc(cl.limit, cancel)
	defer stop()
	req, err := http.NewRequestWithContext(tryCtx, cl.method, c.base+cl.path, nil)
	if err != nil {
		return Downloaded{}, cl.fail(ErrInvalid, 0, "", "the request could not be built", false)
	}
	req.Header.Set("User-Agent", c.agent)
	c.authorize(req.Header)
	resp, err := c.http.Do(req)
	if err != nil {
		return Downloaded{}, c.failed(ctx, tryCtx, cl, err)
	}
	got, err := cl.streamed(ctx, tryCtx, resp, dst, limit, declared)
	closeErr := resp.Body.Close()
	switch {
	case err != nil && closeErr != nil:
		return Downloaded{}, errors.Join(err, closeErr)
	case err != nil:
		return Downloaded{}, err
	case closeErr != nil:
		return Downloaded{}, cl.lost(ctx, tryCtx, "answer cut short")
	}
	return got, nil
}

// streamed judges the answer's status and length, then copies its body to dst.
func (cl call) streamed(ctx, tryCtx context.Context, resp *http.Response, dst io.Writer, limit, declared int64) (Downloaded, error) {
	if e := StatusError(cl.method, cl.path, resp.StatusCode, ""); e != nil {
		return Downloaded{}, e
	}
	switch length := resp.ContentLength; {
	case length > limit:
		return Downloaded{}, cl.fail(ErrTooLarge, resp.StatusCode, "", detailMediaTooLarge, false)
	case length >= 0 && declared >= 0 && length != declared:
		return Downloaded{}, cl.fail(ErrSizeMismatch, resp.StatusCode, "", detailMediaSize, false)
	}
	sum := sha256.New()
	out := &keptWriter{w: dst}
	n, err := io.Copy(io.MultiWriter(out, sum), io.LimitReader(resp.Body, limit+1))
	switch {
	case out.err != nil:
		return Downloaded{}, fmt.Errorf("matrix: write the media: %w", out.err)
	case err != nil:
		return Downloaded{}, cl.lost(ctx, tryCtx, "answer cut short")
	case n > limit:
		return Downloaded{}, cl.fail(ErrTooLarge, resp.StatusCode, "", detailMediaTooLarge, false)
	case declared >= 0 && n != declared:
		return Downloaded{}, cl.fail(ErrSizeMismatch, resp.StatusCode, "", detailMediaSize, false)
	}
	return Downloaded{Size: n, SHA256: hex.EncodeToString(sum.Sum(nil))}, nil
}

// keptWriter is w that keeps the first error w gave, which io.Copy does not tell from a read's.
type keptWriter struct {
	w   io.Writer
	err error
}

func (k *keptWriter) Write(p []byte) (int, error) {
	n, err := k.w.Write(p)
	if err != nil && k.err == nil {
		k.err = err
	}
	return n, err
}
