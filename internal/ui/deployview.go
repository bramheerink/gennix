package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"gennix/internal/app"
	"gennix/internal/configs"
	"gennix/internal/flow"
)

// Deploying from inside the TUI. The steps run in the background (the same
// code as gennix apply) and their output fills a panel. sudo's password is
// asked here, in a hidden field, right before the first step that needs root;
// from then on sudo only runs non-interactively, so it can never prompt
// through the screen. "Keep it?" is a question with a countdown. If gennix
// stops during the trial, the root watchdog switches back by itself.

type deployState struct {
	title     string // the panel's title: "Deploying laptop", "Updating NixOS of laptop"
	failed    string // what the end says when it did not work
	lines     []string
	askQ      string // a yes/no question of the flow (phase "ask")
	askReply  chan bool
	scroll    int    // lines scrolled back from the end (↑↓ pgup pgdn)
	offerSave bool   // it stopped at files edited outside gennix: s saves them
	phase     string // running, password, keep, done
	ch        chan tea.Msg
	pw        textinput.Model
	pwReply   chan string
	pwWrong   bool
	pwUsers   []string // new users still to give a password
	pwFirst   string   // the new password, until it is repeated
	deadline  time.Time
	keep      chan bool
	err       error
	started   time.Time
}

type (
	depLineMsg struct{ s string }
	depPassMsg struct {
		reply chan string
		wrong bool
		term  bool // let sudo ask in the terminal itself (fingerprint, security key)
	}
	depAskMsg struct {
		q     string
		reply chan bool
	}
	depKeepMsg struct {
		deadline time.Time
		reply    chan bool
	}
	depDoneMsg    struct{ err error }
	sudoTermMsg   struct{ err error }
	depTickMsg    struct{}
	userPwDoneMsg struct {
		user string
		err  error
	}
)

func listen(ch chan tea.Msg) tea.Cmd { return func() tea.Msg { return <-ch } }

func depTick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return depTickMsg{} })
}

// lineWriter turns written output into whole lines for the panel.
type lineWriter struct {
	mu  sync.Mutex
	buf string
	ch  chan tea.Msg
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf += string(p)
	for {
		i := strings.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.ch <- depLineMsg{strings.TrimRight(w.buf[:i], "\r")}
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

func (w *lineWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.buf != "" {
		w.ch <- depLineMsg{w.buf}
		w.buf = ""
	}
}

// runDeploy and sudoReady are variables for tests.
var (
	runDeploy = func(ctx context.Context, a *app.App, store *configs.Store, ui flow.UI) error {
		return flow.Deploy(ctx, a, store, flow.Options{}, ui)
	}
	// runUpgrade: gennix update (major: gennix upgrade) from the TUI
	runUpgrade = func(ctx context.Context, a *app.App, store *configs.Store, major bool, ui flow.UI) error {
		return flow.Upgrade(ctx, a, store, flow.UpgradeOptions{Major: major}, ui)
	}
	sudoReady = func() bool { return exec.Command("sudo", "-n", "true").Run() == nil }
	// sudoInTerminal: sudo authenticates with something other than one typed
	// password (fingerprint, security key, one-time code), so it must talk to
	// the terminal itself
	sudoInTerminal = func() bool {
		b, _ := os.ReadFile("/etc/pam.d/sudo")
		s := string(b)
		for _, mod := range []string{"pam_fprintd", "pam_u2f", "pam_yubico", "pam_google_authenticator", "pam_oath", "pam_howdy", "pam_duo"} {
			if strings.Contains(s, mod) {
				return true
			}
		}
		return false
	}
	sudoAccept = func(password string) bool {
		cmd := exec.Command("sudo", "-S", "-v", "-p", "")
		cmd.Stdin = strings.NewReader(password + "\n")
		return cmd.Run() == nil
	}
)

// startDeploy runs gennix apply's steps in the background.
func (m *Model) startDeploy() tea.Cmd {
	return m.startFlow("Deploying "+m.a.ConfigName, "Not deployed (see above).", runDeploy)
}

// startUpgrade runs gennix update (major: gennix upgrade) the same way: it
// asks before saving the new NixOS code, then deploys like A.
func (m *Model) startUpgrade(major bool) tea.Cmd {
	what := "Updating"
	if major {
		what = "Upgrading"
	}
	return m.startFlow(what+" NixOS of "+m.a.ConfigName, "Not changed (see above).",
		func(ctx context.Context, a *app.App, store *configs.Store, ui flow.UI) error {
			return runUpgrade(ctx, a, store, major, ui)
		})
}

// startFlow runs one of the deploying flows in the background: its output in
// a panel, its questions (sudo password, yes or no, keep it?) on screen.
func (m *Model) startFlow(title, failed string, run func(context.Context, *app.App, *configs.Store, flow.UI) error) tea.Cmd {
	ch := make(chan tea.Msg, 256)
	pw := textinput.New()
	pw.EchoMode = textinput.EchoPassword
	pw.EchoCharacter = '•'
	pw.Prompt = "  sudo password: "
	m.dep = &deployState{title: title, failed: failed, phase: "running", ch: ch, pw: pw, started: time.Now()}
	a, store := m.a, m.store
	out := &lineWriter{ch: ch}
	ui := flow.UI{
		Out:            out,
		NonInteractive: true,
		Sudo: func() error {
			if sudoReady() {
				return nil // no password needed (yet)
			}
			term := sudoInTerminal()
			for i := 0; i < 3; i++ {
				reply := make(chan string, 1)
				ch <- depPassMsg{reply: reply, wrong: i > 0, term: term}
				p := <-reply
				switch p {
				case sudoTermOK:
					return nil
				case sudoTermFailed:
					return errors.New("sudo did not accept it. Nothing on your system was changed")
				}
				if p == "" {
					return errors.New("cancelled: no sudo password given. Nothing on your system was changed")
				}
				if sudoAccept(p) {
					return nil
				}
			}
			return errors.New("sudo did not accept the password. Nothing on your system was changed")
		},
		Ask: func(q string) bool {
			reply := make(chan bool, 1)
			ch <- depAskMsg{q: q, reply: reply}
			return <-reply
		},
		Confirm: func(deadline time.Time) bool {
			reply := make(chan bool, 1)
			ch <- depKeepMsg{deadline: deadline, reply: reply}
			select {
			case v := <-reply:
				return v
			case <-time.After(time.Until(deadline) - 10*time.Second): // stay ahead of the watchdog
				out.Write([]byte("No answer: switching back.\n"))
				return false
			}
		},
	}
	go func() {
		err := run(context.Background(), a, store, ui)
		out.flush()
		ch <- depDoneMsg{err}
	}()
	return tea.Batch(listen(ch), depTick())
}

// updateDeploy handles the deploy's messages and keys.
func (m *Model) updateDeploy(msg tea.Msg) tea.Cmd {
	d := m.dep
	switch msg := msg.(type) {
	case depLineMsg:
		d.lines = append(d.lines, msg.s)
		return listen(d.ch)
	case depPassMsg:
		d.phase, d.pwReply, d.pwWrong = "password", msg.reply, msg.wrong
		if msg.term {
			d.phase = "running"
			d.lines = append(d.lines, "sudo asks in the terminal (fingerprint, security key or code)…")
			return tea.Batch(listen(d.ch), sudoTerminal())
		}
		d.pw.SetValue("")
		d.pw.Focus()
		return tea.Batch(listen(d.ch), textinput.Blink)
	case sudoTermMsg:
		if d.pwReply != nil {
			r := sudoTermOK
			if msg.err != nil {
				r = sudoTermFailed
			}
			d.pwReply <- r
			d.pwReply = nil
		}
		return nil
	case depAskMsg:
		d.phase, d.askQ, d.askReply = "ask", msg.q, msg.reply
		return listen(d.ch)
	case depKeepMsg:
		d.phase, d.deadline, d.keep = "keep", msg.deadline, msg.reply
		return listen(d.ch)
	case depDoneMsg:
		d.phase, d.err = "done", msg.err
		if msg.err != nil {
			d.lines = append(d.lines, "", "✗ "+msg.err.Error())
			// stopped by files edited outside gennix: they can be saved right here
			m.refreshOutside()
			d.offerSave = hasOutside(m) && strings.Contains(msg.err.Error(), "changed outside gennix")
			return nil
		}
		// with users.mutableUsers = false NixOS resets passwords at every switch:
		// a password set here would not last
		if b, ok := m.cur["users.mutableUsers"]; ok && strings.TrimSpace(b.Value) == "false" {
			m.newUsers = nil
		}
		// on another machine: never here (the accounts are there, not on this one)
		if m.a.Remote != "" {
			for _, u := range m.newUsers {
				d.lines = append(d.lines, "", "! "+u+" is new on "+m.a.Remote.Host()+" and has no password there yet; set one with: ssh "+string(m.a.Remote)+" passwd "+u)
			}
			m.newUsers = nil
		}
		// users added in this session exist now: give them a password
		for _, u := range m.newUsers {
			if userExists(u) {
				d.pwUsers = append(d.pwUsers, u)
			}
		}
		m.newUsers = nil
		d.nextUserPassword()
		return textinput.Blink
	case userPwDoneMsg:
		if msg.err != nil {
			d.lines = append(d.lines, "", "✗ could not set the password of "+msg.user+" ("+msg.err.Error()+"); set it with: sudo passwd "+msg.user)
		} else {
			d.lines = append(d.lines, "", "✓ "+msg.user+" can log in with the new password")
		}
		d.nextUserPassword()
		return nil
	case depTickMsg:
		if d.phase != "done" {
			return depTick()
		}
		return nil
	case tea.KeyMsg:
		k := msg.String()
		if d.phase == "userpw" {
			return m.userPasswordKey(msg)
		}
		// scroll back through the output (an upgrade's report is long)
		if d.phase != "password" {
			switch k {
			case "up":
				d.scroll = min(len(d.lines), d.scroll+1)
				return nil
			case "pgup":
				d.scroll = min(len(d.lines), d.scroll+10)
				return nil
			case "down":
				d.scroll = max(0, d.scroll-1)
				return nil
			case "pgdown":
				d.scroll = max(0, d.scroll-10)
				return nil
			}
		}
		switch d.phase {
		case "password":
			switch k {
			case "tab":
				// let sudo ask in its own way (fingerprint, security key, code)
				d.pw.SetValue("")
				d.pw.Blur()
				d.phase = "running"
				return sudoTerminal()
			case "enter", "esc":
				v := d.pw.Value()
				if k == "esc" {
					v = ""
				}
				d.pw.SetValue("") // do not keep it around
				d.pw.Blur()
				d.phase = "running"
				d.pwReply <- v
				d.pwReply = nil
				return nil
			}
			var cmd tea.Cmd
			d.pw, cmd = d.pw.Update(msg)
			return cmd
		case "ask":
			switch k {
			case "y", "enter":
				d.phase = "running"
				d.askReply <- true
			case "n", "esc", "ctrl+c":
				d.phase = "running"
				d.askReply <- false
			}
			return nil
		case "keep":
			switch k {
			case "k", "y", "enter":
				d.phase = "running"
				d.keep <- true
			case "r", "n", "esc", "ctrl+c":
				d.phase = "running"
				d.keep <- false
			}
			return nil
		case "done":
			if k == "s" && d.offerSave {
				m.dep = nil
				m.reloadConfig()
				m.rebuild()
				return m.startSaveOutside()
			}
			if k == "enter" || k == "esc" || k == "q" {
				m.dep = nil
				m.reloadConfig()
				m.rebuild()
				return m.checkDrift()
			}
		}
		// running: the deploy finishes first (stopping now is safe anyway:
		// before activation nothing changed, during the trial the watchdog
		// switches back)
	}
	return nil
}

// deployView fills the screen below the header while deploying.
func (m Model) deployView() string {
	d := m.dep
	w, h := m.width, m.height-3
	var bottom []string
	switch d.phase {
	case "running":
		bottom = []string{sSubtle.Render(fmt.Sprintf("  %s working… %ds", spinFrame[int(time.Since(d.started).Seconds())%len(spinFrame)], int(time.Since(d.started).Seconds())))}
	case "password":
		note := "Root rights are needed to activate the new system."
		if d.pwWrong {
			note = "That was not accepted; try again."
		}
		bottom = []string{sYellow.Render("  " + note), d.pw.View(), sSubtle.Render("  enter confirm · tab let sudo ask itself (fingerprint, key) · esc cancel (nothing changes)")}
	case "ask":
		bottom = []string{
			sText.Render("  " + d.askQ),
			"  " + keyHint("y", "yes") + "   " + keyHint("n", "no") + sSubtle.Render("   (no: nothing is saved or changed) · ↑↓ pgup pgdn read back"),
		}
	case "keep":
		left := int(time.Until(d.deadline).Seconds()) - 10
		bottom = []string{
			pill(fmt.Sprintf(" The new system is active on trial · %d s left ", max(0, left)), cYellow),
			sText.Render("  Check that everything works. Keep it?"),
			"  " + keyHint("k", "keep it") + "   " + keyHint("r", "switch back now") + sSubtle.Render("   (no answer: it switches back by itself)"),
		}
	case "userpw":
		bottom = []string{sText.Render("  " + d.pwUsers[0] + " is new on this machine: choose a password for logging in."), d.pw.View(), sSubtle.Render("  enter confirm · esc skip (set it later with sudo passwd " + d.pwUsers[0] + ")")}
	case "done":
		if d.err == nil {
			bottom = []string{sGreen.Render("  ✓ Done."), sSubtle.Render("  enter: back to gennix")}
		} else {
			bottom = []string{sRed.Render("  ✗ " + d.failed), sSubtle.Render("  enter: back to gennix")}
			if d.offerSave {
				bottom = []string{sRed.Render("  ✗ " + d.failed), "  " + keyHint("s", "save those edits now (then apply again)") + "   " + keyHint("enter", "back to gennix")}
			}
		}
	}
	// every line wrapped to the box (an error can be long, or several lines)
	bottom = wrapLines(bottom, w-4)
	room := h - 2 - len(bottom) - 1
	lines := wrapLines(d.lines, w-4)
	end := len(lines) - min(d.scroll, max(0, len(lines)-room))
	lines = lines[max(0, end-room):end]
	var body []string
	body = append(body, lines...)
	for len(body) < room {
		body = append(body, "")
	}
	body = append(body, "")
	body = append(body, bottom...)
	return lipgloss.JoinVertical(lipgloss.Left, m.header(), panel(d.title, body, w, h, true), m.footer())
}

// userExists: the account exists on this machine now.
func userExists(name string) bool {
	_, err := user.Lookup(name)
	return err == nil
}

// nextUserPassword asks for the next new user's password, if any.
func (d *deployState) nextUserPassword() {
	if len(d.pwUsers) == 0 {
		d.phase = "done"
		return
	}
	d.phase, d.pwFirst = "userpw", ""
	d.pw.Prompt = "  password for " + d.pwUsers[0] + ": "
	d.pw.SetValue("")
	d.pw.Focus()
}

// setUserPassword sets a password with chpasswd (sudo is still valid from
// the deploy; it never prompts here).
var setUserPassword = func(name, password string) error {
	cmd := exec.Command("sudo", "-n", "chpasswd")
	cmd.Stdin = strings.NewReader(name + ":" + password + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *Model) userPasswordKey(msg tea.KeyMsg) tea.Cmd {
	d := m.dep
	u := d.pwUsers[0]
	switch msg.String() {
	case "esc":
		d.lines = append(d.lines, "", "No password set for "+u+"; later: sudo passwd "+u)
		d.pwUsers, d.pwFirst = d.pwUsers[1:], ""
		d.pw.SetValue("")
		d.nextUserPassword()
		return nil
	case "enter":
		v := d.pw.Value()
		d.pw.SetValue("")
		switch {
		case v == "":
			return nil
		case d.pwFirst == "":
			d.pwFirst = v
			d.pw.Prompt = "  the same again: "
			return nil
		case v != d.pwFirst:
			d.pwFirst = ""
			d.pw.Prompt = "  password for " + u + ": "
			d.lines = append(d.lines, "The two passwords differ; try again.")
			return nil
		}
		d.pwFirst = ""
		d.pwUsers = d.pwUsers[1:]
		d.phase = "running" // until chpasswd answers, off the UI loop
		return func() tea.Msg { return userPwDoneMsg{u, setUserPassword(u, v)} }
	}
	var cmd tea.Cmd
	d.pw, cmd = d.pw.Update(msg)
	return cmd
}

// replies of the password prompt when sudo asked in the terminal itself
const (
	sudoTermOK     = "\x00sudo-terminal-ok"
	sudoTermFailed = "\x00sudo-terminal-failed"
)

// sudoTerminal hands the terminal to sudo -v for a moment, so it can ask in
// its own way (fingerprint, security key, one-time code); the TUI returns
// afterwards.
func sudoTerminal() tea.Cmd {
	c := exec.Command("sudo", "-v")
	return tea.ExecProcess(c, func(err error) tea.Msg { return sudoTermMsg{err} })
}
