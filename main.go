package main

import (
	"errors"
	"log/slog"
	"os"

	"github.com/frogcreative/gohell/internal/account"
	"github.com/frogcreative/gohell/internal/config"
	"github.com/frogcreative/gohell/internal/hack"
	"github.com/frogcreative/gohell/internal/proxy"
	"github.com/sandertv/gophertunnel/minecraft"
)

const configPath = "config.json"

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("GoHell stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load(configPath)
	if errors.Is(err, config.ErrCreated) {
		log.Info("wrote a default config, set remote_address and start again", "file", configPath)
		return nil
	}
	if err != nil {
		return err
	}

	store, err := hack.NewStore(cfg.SettingsFile, hack.Catalog())
	if err != nil {
		return err
	}
	src, err := account.TokenSource(cfg.TokenFile, log)
	if err != nil {
		return err
	}

	status, err := minecraft.NewForeignStatusProvider(cfg.RemoteAddress)
	if err != nil {
		return err
	}
	defer status.Close()

	listener, err := minecraft.ListenConfig{StatusProvider: status}.Listen("raknet", cfg.LocalAddress)
	if err != nil {
		return err
	}
	defer listener.Close()
	log.Info("GoHell is ready", "listen", cfg.LocalAddress, "remote", cfg.RemoteAddress)

	for {
		c, err := listener.Accept()
		if err != nil {
			return err
		}
		go proxy.Handle(c.(*minecraft.Conn), listener, cfg.RemoteAddress, src, store, log)
	}
}
