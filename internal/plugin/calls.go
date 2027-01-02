package plugin

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/MoeForge/moejs"

	"github.com/nya-owo/cloudy/internal/music"
)

type playbackKey struct{}
type promptKey struct{}
type loginPrompt struct {
	show func(music.SignInPrompt)
	done <-chan struct{} // closed as the sign-in ends
}
type uploadKey struct{}

// ForPlayback lets the current song skip the queue for background work.
func ForPlayback(ctx context.Context) context.Context {
	return context.WithValue(ctx, playbackKey{}, true)
}

type flight struct {
	done    chan struct{}
	promote chan struct{}
	cancel  context.CancelFunc
	waiting int
	answer
}

// Only share reads. Even two identical writes must both reach the service.
func share(method string) bool {
	switch method {
	case "signIn", "signOut", "like", "likeEpisode", "createPlaylist",
		"renamePlaylist", "deletePlaylist", "addToPlaylist", "removeFromPlaylist", "movePlaylistTrack", "savePlaylist", "followArtist", "saveAlbum",
		"subscribeShow", "likeComment", "postComment", "played", "setSetting", "action",
		"cloudy.membership.importCookie", "cloudy.discover.dislike", "cloudy.discover.saveStyleTags", "cloudy.radio.trash",
		"cloudy.library.moveTracks", "cloudy.threads.post", "cloudy.threads.delete", "cloudy.threads.like",
		"cloudy.messages.send", "cloudy.messages.read",
		"cloudy.together.create", "cloudy.together.accept", "cloudy.together.invite", "cloudy.together.heartbeat",
		"cloudy.together.send", "cloudy.together.replace", "cloudy.together.end",
		"cloudy.cloud.delete", "cloudy.cloud.upload", "cloudy.scrobble.start", "cloudy.scrobble.end",
		"cloudy.extras.cloudMatch":
		return false
	}
	return true
}

// signInEnds is how long an aborted sign-in has to stop, before the next.
const signInEnds = time.Second

func callBudget(ctx context.Context, method string) time.Duration {
	switch method {
	case "stream":
		if ctx.Value(playbackKey{}) == true {
			return 6 * time.Second
		}
		return 4 * time.Second
	case "lyrics", "cloudy.cloud.lyrics", "cover":
		return 5 * time.Second
	case "cloudy.radio.fm":
		return 8 * time.Second
	case "cloudy.together.sync", "cloudy.together.heartbeat", "cloudy.together.send", "cloudy.together.replace":
		return 3 * time.Second
	case "cloudy.download.stream":
		return 10 * time.Second
	}
	return 0
}

func (p *Plugin) callContext(ctx context.Context, method string, params, out any) error {
	// Bound each waiter separately. A promoted prefetch may still have a listener.
	if d := callBudget(ctx, method); d > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	root, _, _ := strings.Cut(method, ".")
	data, err := json.Marshal(params)
	if err != nil {
		return err
	}
	key := ""
	// A post-send read must never join a history request started before the send.
	if share(method) && method != "cloudy.messages.history" {
		key = method + string(data)
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return music.ErrRestarting
	}
	if !p.Can(root) {
		p.mu.Unlock()
		return music.ErrUnsupported
	}
	// Calls made for the account stop when it changes, and never share a
	// flight with the next account's.
	accountCall := strings.HasPrefix(method, "cloudy.messages.") || strings.HasPrefix(method, "cloudy.together.") ||
		method == "cloudy.cloud.upload"
	changeAccount := method == "signIn" || method == "signOut"
	importCookie := method == "cloudy.membership.importCookie"
	life := p.life
	parent := life
	if accountCall {
		if p.accountChanges != 0 {
			p.mu.Unlock()
			return music.ErrSignIn
		}
		parent = p.account
		if key != "" {
			key = strconv.FormatUint(p.accountGen, 10) + ":" + key
		}
	}
	if changeAccount {
		p.accountChanges++
		p.cancelAccount()
	}
	f := p.flights[key]
	if f == nil {
		work, cancel := context.WithCancel(parent)
		f = &flight{done: make(chan struct{}), promote: make(chan struct{}, 1), cancel: cancel}
		if key != "" {
			p.flights[key] = f
		}
		go func() {
			defer cancel()
			a := p.run(work, ctx, f, method, data)
			p.mu.Lock()
			if p.flights[key] == f {
				delete(p.flights, key)
			}
			if changeAccount {
				p.accountChanges--
			}
			if (changeAccount && p.accountChanges == 0) || (importCookie && a.err == nil) {
				p.cancelAccount()
				p.accountGen++
				p.account, p.cancelAccount = context.WithCancel(p.life)
			}
			f.answer = a
			close(f.done)
			p.mu.Unlock()
		}()
	}
	f.waiting++
	if method == "stream" && ctx.Value(playbackKey{}) == true {
		select {
		case f.promote <- struct{}{}:
		default:
		}
	}
	p.mu.Unlock()
	select {
	case <-ctx.Done():
		p.mu.Lock()
		f.waiting--
		if f.waiting == 0 {
			if p.flights[key] == f {
				delete(p.flights, key)
			}
			f.cancel()
		}
		p.mu.Unlock()
		return ctx.Err()
	case <-f.done:
		if err := ctx.Err(); err != nil {
			return err
		}
		if f.err != nil && accountCall && parent.Err() != nil && life.Err() == nil {
			return music.ErrNoSource // for the account that was
		}
		if f.err == music.ErrNoSource || f.err != nil && life.Err() != nil {
			return music.ErrRestarting
		}
		if f.err != nil || out == nil {
			return f.err
		}
		return json.Unmarshal(f.json, out)
	}
}

func (p *Plugin) run(ctx, caller context.Context, f *flight, method string, data []byte) answer {
	slot := p.slots
	write := !share(method)
	if write {
		switch {
		case method == "cloudy.cloud.upload":
			slot = p.transfers
		case strings.HasPrefix(method, "cloudy.together."):
			slot = p.roomWrites
		case method == "action":
			slot = p.actions
		default:
			slot = p.writes
		}
	}
	playback := method == "stream" && caller.Value(playbackKey{}) == true
	if !playback {
		select {
		case slot <- struct{}{}:
		case <-ctx.Done():
			return answer{err: music.ErrNoSource}
		case <-f.promote:
			playback = true
		}
	}
	if playback {
		// Prefer the reserved slot even when the background queue is empty.
		select {
		case p.playback <- struct{}{}:
			slot = p.playback
		default:
			select {
			case p.playback <- struct{}{}:
				slot = p.playback
			case slot <- struct{}{}:
			case <-ctx.Done():
				return answer{err: music.ErrNoSource}
			}
		}
	}
	defer func() { <-slot }()
	if write && caller.Err() != nil {
		return answer{err: caller.Err()}
	}
	var upload *uploadFile
	if method == "cloudy.cloud.upload" {
		upload = caller.Value(uploadKey{}).(*uploadFile)
		if err := upload.open(ctx); err != nil {
			return answer{err: err}
		}
		defer upload.close()
	}
	v, err := p.running(ctx)
	if err != nil {
		return answer{err: err}
	}
	ch := make(chan answer, 1)
	var abort moejs.Value
	var cleanup func()
	if !v.loop.RunOnLoop(func(*moejs.Runtime) {
		if ctx.Err() != nil || write && caller.Err() != nil {
			return
		}
		cleanup = v.bind(caller, method)
		v.ask(method, data, func(a answer) {
			if cleanup != nil {
				cleanup()
				cleanup = nil
			}
			ch <- a
		}, &abort)
	}) {
		p.reset(v, false)
		return answer{err: music.ErrNoSource}
	}
	select {
	case a := <-ch:
		if a.err == music.ErrNoSource {
			p.reset(v, false)
		}
		if ctx.Err() == nil {
			if upload != nil && upload.modern && a.err == nil {
				upload.workers.Wait()
				var id string
				if json.Unmarshal(a.json, &id) != nil || strings.TrimSpace(id) == "" || upload.posted && !upload.transferred {
					return answer{err: errUploadTransfer}
				}
				if !upload.posted && upload.progress != nil {
					upload.progress(upload.initial.Size(), upload.initial.Size())
				}
			}
			return a
		}
	case <-ctx.Done():
		v.loop.RunOnLoop(func(rt *moejs.Runtime) {
			if cleanup != nil {
				cleanup()
				cleanup = nil
			}
			if abort.IsObject() {
				rt.CallFunction(abort, moejs.Undefined())
			}
		})
		if method == "signIn" {
			// host.signInPrompt can't tell which sign-in it is called for: what
			// this one still says, on its way out, would show as the next's.
			p.mu.Lock()
			life := p.life
			p.mu.Unlock()
			select {
			case <-ch:
			case <-time.After(signInEnds):
			case <-v.stopped:
			case <-life.Done():
			}
		}
	case <-v.stopped:
		p.reset(v, false)
	}
	return answer{err: music.ErrNoSource}
}

// Only the event loop touches callbacks and file handles associated with JS calls.
func (v *vm) bind(ctx context.Context, method string) func() {
	switch method {
	case "signIn":
		token := ctx.Value(promptKey{}).(*loginPrompt)
		v.prompt = token
		return func() {
			if v.prompt == token {
				v.prompt = nil
			}
		}
	case "cloudy.cloud.upload":
		u := ctx.Value(uploadKey{}).(*uploadFile)
		v.uploads[u.handle] = u
		return func() { delete(v.uploads, u.handle); u.cancel() }
	}
	return nil
}

const hangLimit = 3 * time.Second

// Loading the module may itself call the host, so don't hold p.mu here.
func (p *Plugin) running(ctx context.Context) (*vm, error) {
	p.starting.Lock()
	defer p.starting.Unlock()
	p.mu.Lock()
	v, life := p.vm, p.life
	p.mu.Unlock()
	if ctx.Err() != nil {
		return nil, music.ErrNoSource
	}
	if v != nil {
		select {
		case <-v.stopped:
			p.reset(v, false)
			return nil, music.ErrNoSource
		default:
			return v, nil
		}
	}
	v, err := p.start(life)
	if err != nil {
		if life.Err() != nil {
			return nil, music.ErrNoSource
		}
		return nil, err
	}
	p.mu.Lock()
	if life.Err() != nil {
		p.mu.Unlock()
		v.close()
		return nil, music.ErrNoSource
	}
	p.vm = v
	p.mu.Unlock()
	go p.watch(life, v)
	return v, nil
}

// A slow promise leaves the loop free to answer a probe. A JS spin doesn't.
func (p *Plugin) watch(life context.Context, v *vm) {
	tick := time.NewTicker(hangLimit)
	defer tick.Stop()
	defer p.reset(v, false)
	var pong chan struct{}
	for {
		select {
		case <-life.Done():
			return
		case <-v.stopped:
			return
		case <-tick.C:
			if v.hostDepth.Load() != 0 {
				pong = nil
				continue
			}
			if pong != nil {
				select {
				case <-pong:
				default:
					return
				}
			}
			ack := make(chan struct{})
			if !v.loop.RunOnLoop(func(*moejs.Runtime) { close(ack) }) {
				return
			}
			pong = ack
		}
	}
}

func (p *Plugin) Close() {
	p.reset(nil, true)
	if s := p.host.Sources; s != nil {
		id := p.manifest.ID
		if src, _ := s.Of(music.Ref{Source: id}); src == p {
			s.Remove(id)
		}
	}
}

func (p *Plugin) reset(expected *vm, closing bool) {
	p.mu.Lock()
	if expected != nil && p.vm != expected {
		p.mu.Unlock()
		return
	}
	v := p.vm
	p.vm = nil
	if closing && !p.closed && p.events != nil {
		close(p.events)
	}
	p.closed = p.closed || closing
	p.stop()
	clear(p.flights)
	if !p.closed {
		p.life, p.stop = context.WithCancel(context.Background())
		p.account, p.cancelAccount = context.WithCancel(p.life)
	}
	if v != nil {
		p.shutdown.Go(v.close)
	}
	p.mu.Unlock()
}
