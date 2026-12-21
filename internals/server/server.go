package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/logger"
	wspath "github.com/kloudkit/ws-cli/internals/path"
	"github.com/kloudkit/ws-cli/internals/styles"
)

type Config struct {
	Port int
	Bind string
}

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

type responseRecorder struct {
	http.ResponseWriter
	status int
	size   int
}

func (r *responseRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	n, err := r.ResponseWriter.Write(b)
	r.size += n
	return n, err
}

func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func Listen(config Config) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort(config.Bind, strconv.Itoa(config.Port)))
}

func Serve(config Config, handler http.Handler, w io.Writer, announce func(url string)) error {
	listener, err := Listen(config)
	if err != nil {
		return err
	}

	return serve(listener, handler, w, announce)
}

func serve(listener net.Listener, handler http.Handler, w io.Writer, announce func(url string)) error {
	announce(DisplayURL(listener.Addr()))
	PrintStop(w)

	return Handle(context.Background(), listener, handler, w)
}

func Handle(ctx context.Context, listener net.Listener, handler http.Handler, w io.Writer) error {
	srv := &http.Server{Handler: accessLog(handler, w)}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()

	err := srv.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) || errors.Is(err, net.ErrClosed) {
		return nil
	}

	return err
}

func Confined(dir string) (http.Handler, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(real)
	if err != nil {
		return nil, err
	}

	site := root.FS()
	files := http.FileServerFS(site)

	return http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		if !servable(site, real, req.URL.Path) {
			http.NotFound(rw, req)
			return
		}

		files.ServeHTTP(rw, req)
	}), nil
}

func servable(site fs.FS, dir, urlPath string) bool {
	if dotted(urlPath) {
		return false
	}

	name := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if name == "" {
		name = "."
	}

	info, err := fs.Stat(site, name)
	if err != nil {
		return false
	}

	if info.IsDir() {
		name = path.Join(name, "index.html")
		if _, err := fs.Stat(site, name); err != nil {
			return false
		}
	}

	resolved, err := filepath.EvalSymlinks(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		return false
	}

	relative, err := filepath.Rel(dir, resolved)

	return err == nil && !dotted(filepath.ToSlash(relative))
}

func dotted(slashPath string) bool {
	for _, segment := range strings.Split(slashPath, "/") {
		if strings.HasPrefix(segment, ".") {
			return true
		}
	}

	return false
}

func PrintStop(w io.Writer) {
	fmt.Fprintln(w)
	styles.PrintMuted(w, "Press Ctrl+C to stop")
}

func LogRequest(w io.Writer, fields ...any) {
	logger.Log(w, "info", strings.TrimSuffix(fmt.Sprintln(fields...), "\n"), 0, true)
}

func accessLog(next http.Handler, w io.Writer) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		start := time.Now()
		rec := &responseRecorder{ResponseWriter: rw, status: http.StatusOK}

		next.ServeHTTP(rec, req)

		LogRequest(w, req.Method, req.URL.Path, rec.status, time.Since(start), req.RemoteAddr, rec.size)
	})
}

func ResolveToken(value string) (string, error) {
	token := value

	if value == "auto" {
		token = rand.Text()
	} else if file, ok := strings.CutPrefix(value, "file:"); ok {
		if file == "" {
			return "", errors.New("--token=file: requires a path")
		}

		var err error
		if token, err = config.ReadSecretFile(wspath.ExpandHome(file)); err != nil {
			return "", err
		}
	}

	if !tokenPattern.MatchString(token) {
		return "", errors.New("token must be one or more of [A-Za-z0-9._~+/-] followed by optional '='")
	}

	return token, nil
}

func Gate(next http.Handler, token string) http.Handler {
	if token == "" {
		return next
	}

	name, session := "ws-serve-"+rand.Text(), rand.Text()

	return http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		queried := matches(req.URL.Query().Get("token"), token)
		if queried {
			http.SetCookie(rw, &http.Cookie{Name: name, Value: session, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
		}

		if queried && req.Header.Get("Sec-Fetch-Mode") == "navigate" {
			var kept []string
			for pair := range strings.SplitSeq(req.URL.RawQuery, "&") {
				if key, _, _ := strings.Cut(pair, "="); key != "token" {
					kept = append(kept, pair)
				}
			}

			target := req.URL.EscapedPath()
			if len(kept) > 0 {
				target += "?" + strings.Join(kept, "&")
			}

			http.Redirect(rw, req, target, http.StatusSeeOther)
			return
		}

		scheme, bearer, _ := strings.Cut(req.Header.Get("Authorization"), " ")
		cookie, _ := req.Cookie(name)

		if queried || (strings.EqualFold(scheme, "Bearer") && matches(bearer, token)) || (cookie != nil && matches(cookie.Value, session)) {
			next.ServeHTTP(rw, req)
			return
		}

		rw.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(rw, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
	})
}

func matches(got, want string) bool {
	a, b := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))

	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func DisplayURL(addr net.Addr) string {
	host, port := "localhost", ""

	if tcp, ok := addr.(*net.TCPAddr); ok {
		port = strconv.Itoa(tcp.Port)
		if !tcp.IP.IsUnspecified() && !tcp.IP.IsLoopback() {
			host = tcp.IP.String()
		}
	}

	return "http://" + net.JoinHostPort(host, port)
}
