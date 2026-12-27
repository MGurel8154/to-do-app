// takvim: kişisel takvim ve to-do sunucusu.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"golang.org/x/term"

	"takvim/internal/cli"
	"takvim/internal/notify"
	"takvim/internal/server"
	"takvim/internal/store"
	"takvim/web"
)

const usage = `Kullanım:
  takvim serve    [-db dosya] [-addr 127.0.0.1:8080]
  takvim user add [-db dosya] -email adres
  takvim passwd   [-db dosya] -email adres

Terminalden kullanım (hesap ayarlarından alınan erişim anahtarıyla):
` + cli.Usage

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hata:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := strings.Join(args[:min(1, len(args))], "")
	rest := args[min(1, len(args)):]
	if slices.Contains(cli.Commands, command) {
		app, err := cli.New(os.Stdout, func() (string, error) { return readSecret("Erişim anahtarı: ") })
		if err != nil {
			return err
		}
		return app.Run(command, rest)
	}
	if command == "user" && len(rest) > 0 && rest[0] == "add" {
		command, rest = "user add", rest[1:]
	}

	flags := flag.NewFlagSet(command, flag.ExitOnError)
	db := flags.String("db", defaultDB(), "veritabanı dosyası")
	var addr, email string
	switch command {
	case "serve":
		flags.StringVar(&addr, "addr", "127.0.0.1:8080", "dinlenecek adres")
	case "user add":
		flags.StringVar(&email, "email", "", "e-posta")
	case "passwd":
		flags.StringVar(&email, "email", "", "e-posta")
	default:
		return errors.New("bilinmeyen komut\n" + usage)
	}
	flags.Parse(rest)

	// Adres veritabanından önce alınır: eski sürüm hâlâ çalışıyorsa veriler onun altından yükseltilmez.
	var listener net.Listener
	if command == "serve" {
		var err error
		if listener, err = net.Listen("tcp", addr); err != nil {
			return err
		}
		defer listener.Close()
	}

	st, err := store.Open(*db)
	if err != nil {
		return fmt.Errorf("veritabanı açılamadı (%s): %w", *db, err)
	}
	defer st.Close()

	if command == "serve" {
		return serve(st, listener)
	}
	return account(st, command, strings.TrimSpace(email))
}

func defaultDB() string {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "takvim", "takvim.db")
}

func account(st *store.Store, command, email string) error {
	if !strings.Contains(email, "@") {
		return errors.New("-email gerekli")
	}
	password, err := readPassword()
	if err != nil {
		return err
	}
	if len([]rune(password)) < server.MinPassword {
		return fmt.Errorf("parola en az %d karakter olmalı", server.MinPassword)
	}
	hash := server.HashPassword(password)
	if command == "passwd" {
		err = st.SetPassword(context.Background(), email, hash)
		if errors.Is(err, store.ErrNotFound) {
			return errors.New("böyle bir hesap yok")
		}
	} else {
		err = st.CreateUser(context.Background(), email, hash)
		if errors.Is(err, store.ErrExists) {
			return errors.New("bu e-postayla hesap zaten var")
		}
	}
	if err == nil {
		fmt.Println("Tamam.")
	}
	return err
}

// readPassword terminalde parolayı iki kez sorar.
func readPassword() (string, error) {
	first, err := readSecret("Parola: ")
	if err != nil || !term.IsTerminal(int(os.Stdin.Fd())) {
		return first, err
	}
	second, err := readSecret("Parola (tekrar): ")
	if err == nil && first != second {
		err = errors.New("parolalar aynı değil")
	}
	return first, err
}

// readSecret yazılanı terminalde göstermez; girdi borudan gelirse ilk satırı okur.
func readSecret(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if errors.Is(err, io.EOF) {
			err = nil
		}
		return strings.TrimRight(line, "\r\n"), err
	}
	fmt.Print(prompt)
	b, err := term.ReadPassword(fd)
	fmt.Println()
	return string(b), err
}

func serve(st *store.Store, listener net.Listener) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	notifier, err := notify.New(ctx, st)
	if err != nil {
		return err
	}
	go notifier.Run(ctx)
	go func() {
		for {
			if err := st.Cleanup(ctx, time.Now()); err != nil && ctx.Err() == nil {
				slog.Error("temizlik başarısız", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(24 * time.Hour):
			}
		}
	}()

	srv := &http.Server{
		Handler:           server.New(st, notifier, web.Files()),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, WriteTimeout: time.Minute, IdleTimeout: 2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(listener) }()
	slog.Info("takvim çalışıyor", "adres", "http://"+listener.Addr().String())
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}
