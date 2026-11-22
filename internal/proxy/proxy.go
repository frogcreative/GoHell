package proxy

import (
	"errors"
	"log/slog"
	"sync"

	"github.com/frogcreative/gohell/internal/hack"
	"github.com/sandertv/gophertunnel/minecraft"
	"golang.org/x/oauth2"
)

type relay struct {
	client   *minecraft.Conn
	server   *minecraft.Conn
	listener *minecraft.Listener
	session  *hack.Session
	log      *slog.Logger
	once     sync.Once
}

// Handle joins the remote server on behalf of client and relays packets until either side drops.
func Handle(client *minecraft.Conn, l *minecraft.Listener, remote string, src oauth2.TokenSource, store *hack.Store, log *slog.Logger) {
	name := client.IdentityData().DisplayName
	server, err := minecraft.Dialer{
		TokenSource: src,
		ClientData:  client.ClientData(),
	}.Dial("raknet", remote)
	if err != nil {
		log.Error("dial remote server", "player", name, "err", err)
		_ = l.Disconnect(client, "GoHell could not reach the server: "+err.Error())
		return
	}

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := client.StartGame(server.GameData()); err != nil {
			errs <- err
		}
	}()
	go func() {
		defer wg.Done()
		if err := server.DoSpawn(); err != nil {
			errs <- err
		}
	}()
	wg.Wait()
	close(errs)
	if err := <-errs; err != nil {
		log.Error("spawn", "player", name, "err", err)
		_ = server.Close()
		_ = l.Disconnect(client, "GoHell could not finish the login")
		return
	}

	log.Info("player joined", "player", name, "remote", remote)
	r := &relay{
		client:   client,
		server:   server,
		listener: l,
		session:  hack.NewSession(client, server, store, log),
		log:      log,
	}
	go r.fromClient()
	go r.fromServer()
}

func (r *relay) close(reason string) {
	r.once.Do(func() {
		_ = r.server.Close()
		_ = r.listener.Disconnect(r.client, reason)
		r.log.Info("player left", "reason", reason)
	})
}

func (r *relay) fromClient() {
	defer r.close("connection lost")
	for {
		pk, err := r.client.ReadPacket()
		if err != nil {
			return
		}
		if r.session.HandleClient(pk) {
			if err := r.server.WritePacket(pk); err != nil {
				var disc minecraft.DisconnectError
				if errors.As(err, &disc) {
					r.close(disc.Error())
				}
				return
			}
		}
		r.session.Flush()
	}
}

func (r *relay) fromServer() {
	defer r.close("connection lost")
	for {
		pk, err := r.server.ReadPacket()
		if err != nil {
			var disc minecraft.DisconnectError
			if errors.As(err, &disc) {
				r.close(disc.Error())
			}
			return
		}
		if r.session.HandleServer(pk) {
			if err := r.client.WritePacket(pk); err != nil {
				return
			}
		}
	}
}
