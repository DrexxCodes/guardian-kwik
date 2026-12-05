package e2e

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/drexx-technologies/guardian/internal/app"
	"github.com/drexx-technologies/guardian/internal/cli"
	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// recRep records stage messages so tests can read what the user would see.
type recRep struct{ msgs []string }

func (r *recRep) Stage(m string)                { r.msgs = append(r.msgs, m) }
func (r *recRep) Progress(string, int64, int64) {}
func (r *recRep) text() string                  { return strings.Join(r.msgs, "\n") }

type crew struct {
	e                 *env
	alice, bob, carol *dev
}

// newCrew makes alice the creator of "demo" (pushed as 1.0.0) and bob and
// carol contributors who have pulled it. Nobody is a server admin.
func newCrew(t *testing.T) *crew {
	t.Helper()
	e := newEnv(t)
	for _, n := range []string{"alice", "bob", "carol"} {
		e.createUser(n, false)
	}
	c := &crew{e: e, alice: e.newDev("alice"), bob: e.newDev("bob"), carol: e.newDev("carol")}
	c.alice.connectAndLogin(e, "alice")
	c.alice.init("demo")
	c.alice.seedNodeProject()
	if _, err := c.alice.app.Push(ctx, c.alice.work, app.PushOptions{Version: "1.0.0"}, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}
	for _, d := range []*dev{c.bob, c.carol} {
		user := "bob"
		if d == c.carol {
			user = "carol"
		}
		d.connectAndLogin(e, user)
		if _, err := d.app.Restore(ctx, app.RestoreOptions{Project: "demo", Dir: d.work}, app.NopReporter{}); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func (d *dev) push(opt app.PushOptions) (*app.PushResult, error) {
	return d.app.Push(ctx, d.work, opt, app.NopReporter{})
}

func (d *dev) mustPush(opt app.PushOptions) *app.PushResult {
	d.t.Helper()
	r, err := d.push(opt)
	if err != nil {
		d.t.Fatalf("push %+v: %v", opt, err)
	}
	return r
}

func TestChannelsMakeVersionLabels(t *testing.T) {
	c := newCrew(t)
	a := c.alice
	want := map[string]string{"alpha": "1.0.7-alpha", "beta": "1.0.7-beta", "RC": "1.0.7-rc", "rc": "", "prime": "1.0.7"}
	n := 0
	for _, ch := range []string{"alpha", "beta", "RC", "prime"} {
		n++
		a.write("src/main.ts", strings.Repeat("x", n)+"\n", 0o644)
		r := a.mustPush(app.PushOptions{Version: "1.0.7", Channel: ch})
		if r.Snapshot.Version != want[ch] || r.Snapshot.RenamedFrom != "" {
			t.Fatalf("%s: got %+v", ch, r.Snapshot)
		}
		wantCh := strings.ToLower(ch)
		if r.Snapshot.Channel != wantCh {
			t.Fatalf("%s: channel %q", ch, r.Snapshot.Channel)
		}
	}
	conn, _ := a.app.Connect(config.Project{})
	list, _ := conn.Client.ListSnapshots(ctx, "demo")
	have := map[string]bool{}
	for _, s := range list {
		have[s.Version] = true
	}
	for _, v := range []string{"1.0.0", "1.0.7", "1.0.7-alpha", "1.0.7-beta", "1.0.7-rc"} {
		if !have[v] {
			t.Fatalf("v1.0.7 should have %s among %v", v, have)
		}
	}
	// no version given: the timestamp gets the channel suffix
	a.write("src/main.ts", "ts\n", 0o644)
	if r := a.mustPush(app.PushOptions{Channel: "beta"}); !strings.HasSuffix(r.Snapshot.Version, "-beta") {
		t.Fatalf("timestamp beta: %s", r.Snapshot.Version)
	}
	// the suffix is not doubled
	a.write("src/main.ts", "dbl\n", 0o644)
	if r := a.mustPush(app.PushOptions{Version: "2.0.0-beta", Channel: "beta"}); r.Snapshot.Version != "2.0.0-beta" {
		t.Fatalf("doubled suffix: %s", r.Snapshot.Version)
	}
	// same content on another channel is a different version
	b1 := a.mustPush(app.PushOptions{Version: "3.0.0", Channel: "beta"}) // identical to dbl? no: new label
	if b1.AlreadyPushed {
		// identical content to 2.0.0-beta but an explicit new label is its own version
		t.Fatalf("explicit new version must be created: %+v", b1)
	}
	// unknown channel
	if _, err := a.push(app.PushOptions{Version: "4.0.0", Channel: "gamma"}); !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("unknown channel: %v", err)
	}
}

func TestDuplicateVersionSuffixesAndForceBumps(t *testing.T) {
	c := newCrew(t)
	a := c.alice
	conn, _ := a.app.Connect(config.Project{})
	orig, _ := conn.Client.GetSnapshot(ctx, "demo", "1.0.0")

	// Same name, new content: -a with the notice the user asked for.
	a.write("src/main.ts", "v2\n", 0o644)
	rep := &recRep{}
	r, err := a.app.Push(ctx, a.work, app.PushOptions{Version: "1.0.0"}, rep)
	if err != nil || r.Snapshot.Version != "1.0.0-a" || r.Snapshot.RenamedFrom != "1.0.0" {
		t.Fatalf("%+v %v", r.Snapshot, err)
	}
	for _, want := range []string{
		"A version like this already exists on the gdrn server, gdrn will make this version 1.0.0-a",
		"Hint: if you wanted to completely eviscerate the current version use the --force flag.",
	} {
		if !strings.Contains(rep.text(), want) {
			t.Fatalf("notice missing %q in:\n%s", want, rep.text())
		}
	}
	a.write("src/main.ts", "v3\n", 0o644)
	if r := a.mustPush(app.PushOptions{Version: "1.0.0"}); r.Snapshot.Version != "1.0.0-b" {
		t.Fatalf("want -b: %s", r.Snapshot.Version)
	}
	// Identical content under the same name is a no-op, not another suffix.
	if r := a.mustPush(app.PushOptions{Version: "1.0.0-b"}); !r.AlreadyPushed {
		t.Fatalf("identical content should not make a version: %+v", r.Snapshot)
	}

	// --force replaces the version; the old one is kept as bumped #1.
	a.write("src/main.ts", "forced\n", 0o644)
	f := a.mustPush(app.PushOptions{Version: "1.0.0", Force: true, Message: "redo"})
	if f.Snapshot.Version != "1.0.0" || f.Snapshot.RenamedFrom != "" || f.Snapshot.BumpedRef != "1" {
		t.Fatalf("force: %+v", f.Snapshot)
	}
	live, _ := conn.Client.GetSnapshot(ctx, "demo", "1.0.0")
	if live.ManifestHash == orig.ManifestHash || live.Message != "redo" {
		t.Fatalf("1.0.0 should now be the forced content: %+v", live)
	}
	bumped, err := conn.Client.ListBumped(ctx, "demo", false)
	if err != nil || len(bumped) != 1 || bumped[0].Version != "1.0.0" || bumped[0].ManifestHash != orig.ManifestHash || bumped[0].Seq != 1 {
		t.Fatalf("bumped: %+v %v", bumped, err)
	}
	// nothing is destroyed, the old archive is still there to restore
	// Force with identical content is a no-op: no needless bump.
	if r := a.mustPush(app.PushOptions{Version: "1.0.0", Force: true}); !r.AlreadyPushed {
		t.Fatalf("identical forced push: %+v", r)
	}
	if b, _ := conn.Client.ListBumped(ctx, "demo", false); len(b) != 1 {
		t.Fatalf("no new bump expected: %+v", b)
	}
	// Force on a name that does not exist just creates it.
	a.write("src/main.ts", "fresh\n", 0o644)
	if r := a.mustPush(app.PushOptions{Version: "7.0.0", Force: true}); r.Snapshot.BumpedRef != "" || r.Snapshot.Version != "7.0.0" {
		t.Fatalf("force on a free name: %+v", r.Snapshot)
	}

	// Bare restore: old name is taken, so the first free suffix (-a, -b taken) is -c.
	res, err := conn.Client.RestoreBumped(ctx, "demo", "1", "")
	if err != nil || res.Snapshot.Version != "1.0.0-c" || res.Snapshot.ManifestHash != orig.ManifestHash || res.Snapshot.ID != orig.ID {
		t.Fatalf("bare restore: %+v %v", res, err)
	}
	if b, _ := conn.Client.ListBumped(ctx, "demo", false); len(b) != 0 {
		t.Fatalf("restored entries leave the default list: %+v", b)
	}
	if b, _ := conn.Client.ListBumped(ctx, "demo", true); len(b) != 1 || !b[0].Restored || b[0].RestoredAs != "1.0.0-c" {
		t.Fatalf("--all keeps history: %+v", b)
	}
	if _, err := conn.Client.RestoreBumped(ctx, "demo", "1", ""); !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("restoring twice: %v", err)
	}

	// A second bump, restored by version name and under an explicit new name.
	a.write("src/main.ts", "forced again\n", 0o644)
	a.mustPush(app.PushOptions{Version: "1.0.0", Force: true})
	if _, err := conn.Client.RestoreBumped(ctx, "demo", "2", "1.0.0-a"); !errors.Is(err, gerr.ErrVersionExists) {
		t.Fatalf("explicit taken name: %v", err)
	}
	res, err = conn.Client.RestoreBumped(ctx, "demo", "1.0.0", "1.0.0-rescued")
	if err != nil || res.Snapshot.Version != "1.0.0-rescued" || res.Bumped.Seq != 2 {
		t.Fatalf("restore by version name under a new version: %+v %v", res, err)
	}
	if _, err := conn.Client.RestoreBumped(ctx, "demo", "99", ""); !errors.Is(err, gerr.ErrBumpedNotFound) {
		t.Fatalf("unknown bumped: %v", err)
	}
	// the restored content is the real thing: pull it
	dst := t.TempDir()
	if _, err := a.app.Restore(ctx, app.RestoreOptions{Project: "demo", Version: "1.0.0-c", Dir: dst}, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "src/main.ts")); string(b) != "export const x = 1\n" {
		t.Fatalf("restored content: %q", b)
	}
}

func TestContributorSubmitsAndCreatorApproves(t *testing.T) {
	c := newCrew(t)
	a, b, k := c.alice, c.bob, c.carol
	conn, _ := a.app.Connect(config.Project{})

	b.write("src/main.ts", "export const x = 'bob fixed it'\n", 0o644)
	r := b.mustPush(app.PushOptions{Message: "Fix the login bug", Version: "1.1.0"})
	if r.Role != "ctbr" || r.Submission == nil || r.Snapshot.ID != "" {
		t.Fatalf("a contributor's push is a submission, not a version: %+v", r)
	}
	if r.Submission.Seq != 1 || r.Submission.Status != "pending" || r.Submission.Author != "bob" || r.Submission.ProposedVersion != "1.1.0" {
		t.Fatalf("submission: %+v", r.Submission)
	}
	if list, _ := conn.Client.ListSnapshots(ctx, "demo"); len(list) != 1 {
		t.Fatalf("no new version may appear: %v", list)
	}
	// Sending the same content again does not pile up copies.
	again := b.mustPush(app.PushOptions{Message: "again"})
	if again.Submission == nil || again.Submission.ID != r.Submission.ID {
		t.Fatalf("idempotent: %+v", again.Submission)
	}

	// Creator sees it with the message; other contributors do not.
	subs, err := conn.Client.ListSubmissions(ctx, "demo", false)
	if err != nil || len(subs) != 1 || subs[0].Message != "Fix the login bug" || subs[0].Author != "bob" {
		t.Fatalf("creator list: %+v %v", subs, err)
	}
	kc, _ := k.app.Connect(config.Project{})
	if mine, _ := kc.Client.ListSubmissions(ctx, "demo", true); len(mine) != 0 {
		t.Fatalf("carol must not see bob's: %+v", mine)
	}
	if _, err := kc.Client.GetSubmission(ctx, r.Submission.ID); !errors.Is(err, gerr.ErrSubmissionNotFound) {
		t.Fatalf("carol GetSubmission: %v", err)
	}
	if _, err := kc.Client.DismissSubmission(ctx, r.Submission.ID); !errors.Is(err, gerr.ErrSubmissionNotFound) {
		t.Fatalf("carol Dismiss: %v", err)
	}
	bc, _ := b.app.Connect(config.Project{})
	if mine, _ := bc.Client.ListSubmissions(ctx, "demo", false); len(mine) != 1 {
		t.Fatalf("bob sees his own: %+v", mine)
	}

	// Contributor-only restrictions come with a helpful error.
	for name, opt := range map[string]app.PushOptions{
		"channel": {Channel: "beta"}, "force": {Force: true}, "approve": {Approve: "1"},
	} {
		if _, err := b.push(opt); !errors.Is(err, gerr.ErrInvalidInput) || !strings.Contains(err.Error(), "creator") {
			t.Fatalf("contributor %s: %v", name, err)
		}
	}
	// The creator does not submit; they push.
	if _, err := conn.Client.SubmitSnapshot(ctx, "demo", mustSubmitReq(t, a)); !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("creator submit: %v", err)
	}

	// Creator pulls the contribution to review it...
	found, err := a.app.FindSubmission(ctx, conn.Client, "demo", "1")
	if err != nil || found.ID != r.Submission.ID {
		t.Fatalf("find by number: %+v %v", found, err)
	}
	review := t.TempDir()
	if _, err := a.app.Restore(ctx, app.RestoreOptions{Project: "demo", Version: found.ID, Dir: review}, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(review, "src/main.ts")); string(got) != "export const x = 'bob fixed it'\n" {
		t.Fatalf("pulled contribution: %q", got)
	}
	// ...and a contributor may pull their own.
	if _, err := b.app.Restore(ctx, app.RestoreOptions{Project: "demo", Version: found.ID, Dir: t.TempDir()}, app.NopReporter{}); err != nil {
		t.Fatalf("author pull: %v", err)
	}
	if _, err := k.app.Restore(ctx, app.RestoreOptions{Project: "demo", Version: found.ID, Dir: t.TempDir()}, app.NopReporter{}); err == nil {
		t.Fatal("carol must not be able to pull bob's contribution")
	}

	// ...then pushes it back to approve it.
	a.write("src/main.ts", "export const x = 'bob fixed it'\n", 0o644)
	ap := a.mustPush(app.PushOptions{Version: "1.1.0", Approve: "1", Message: "merged bob's fix"})
	if ap.Snapshot.Version != "1.1.0" || ap.Approved == nil || ap.Approved.Status != "approved" ||
		ap.Approved.ApprovedVersion != "1.1.0" || ap.Approved.ResolvedBy != "alice" {
		t.Fatalf("approve: %+v approved=%+v", ap.Snapshot, ap.Approved)
	}
	if left, _ := conn.Client.ListSubmissions(ctx, "demo", false); len(left) != 0 {
		t.Fatalf("approved is no longer pending: %+v", left)
	}
	if all, _ := conn.Client.ListSubmissions(ctx, "demo", true); len(all) != 1 || all[0].Status != "approved" {
		t.Fatalf("history: %+v", all)
	}
	if _, err := a.push(app.PushOptions{Version: "1.1.1", Approve: "1"}); !errors.Is(err, gerr.ErrSubmissionClosed) {
		t.Fatalf("approving twice: %v", err)
	}
	if _, err := a.push(app.PushOptions{Version: "1.1.1", Approve: "42"}); !errors.Is(err, gerr.ErrSubmissionNotFound) {
		t.Fatalf("approving nothing: %v", err)
	}
	if _, err := a.push(app.PushOptions{Version: "1.1.1", Approve: "nope"}); !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("approving garbage: %v", err)
	}
	// Bob now gets his change back as a real version.
	if _, err := b.app.Restore(ctx, app.RestoreOptions{Project: "demo", Version: "1.1.0", Dir: b.work, Force: true}, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}
}

// mustSubmitReq builds a valid submit request from the latest version's
// content (already on the server), to test who may call the endpoint.
func mustSubmitReq(t *testing.T, d *dev) models.SubmitRequest {
	t.Helper()
	conn, _ := d.app.Connect(config.Project{})
	latest, _ := conn.Client.GetSnapshot(ctx, "demo", "latest")
	return models.SubmitRequest{ArchiveHash: latest.ArchiveHash, Manifest: mustManifest(t, conn.Client, latest.ID)}
}

func TestDismissAndWithdraw(t *testing.T) {
	c := newCrew(t)
	a, b, k := c.alice, c.bob, c.carol
	b.write("src/main.ts", "b\n", 0o644)
	k.write("src/main.ts", "k\n", 0o644)
	sb := b.mustPush(app.PushOptions{Message: "bob"}).Submission
	sk := k.mustPush(app.PushOptions{Message: "carol"}).Submission
	if sb.Seq != 1 || sk.Seq != 2 {
		t.Fatalf("numbers are per project and in order: %d %d", sb.Seq, sk.Seq)
	}
	ac, _ := a.app.Connect(config.Project{})
	bc, _ := b.app.Connect(config.Project{})
	kc, _ := k.app.Connect(config.Project{})

	if _, err := kc.Client.DismissSubmission(ctx, sb.ID); !errors.Is(err, gerr.ErrSubmissionNotFound) {
		t.Fatalf("carol dismissing bob's: %v", err)
	}
	got, err := bc.Client.DismissSubmission(ctx, sb.ID) // withdraw own
	if err != nil || got.Status != "dismissed" || got.ResolvedBy != "bob" {
		t.Fatalf("withdraw: %+v %v", got, err)
	}
	got, err = ac.Client.DismissSubmission(ctx, sk.ID) // creator declines
	if err != nil || got.Status != "dismissed" || got.ResolvedBy != "alice" {
		t.Fatalf("dismiss: %+v %v", got, err)
	}
	if _, err := ac.Client.DismissSubmission(ctx, sk.ID); !errors.Is(err, gerr.ErrSubmissionClosed) {
		t.Fatalf("dismiss twice: %v", err)
	}
	if left, _ := ac.Client.ListSubmissions(ctx, "demo", false); len(left) != 0 {
		t.Fatalf("nothing pending: %+v", left)
	}
	// A dismissed submission cannot be approved.
	if _, err := a.push(app.PushOptions{Version: "9.0.0", Approve: "2"}); !errors.Is(err, gerr.ErrSubmissionClosed) {
		t.Fatalf("approve dismissed: %v", err)
	}
}

func TestFirstToCreateIsCreatorAndAdminsOperate(t *testing.T) {
	c := newCrew(t)
	b := c.bob
	// Bob creates a brand-new project: he is its creator and alice is the contributor.
	bobsDir := t.TempDir()
	if _, err := b.app.Init(bobsDir, "bobs-proj", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(bobsDir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bobsDir, "src/main.ts"), []byte("export const bob = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := b.app.Push(ctx, bobsDir, app.PushOptions{Version: "0.1.0"}, app.NopReporter{})
	if err != nil || r.Role != "ctor" || r.Snapshot.Version != "0.1.0" {
		t.Fatalf("bob creates: %+v %v", r, err)
	}
	a := c.alice
	other := t.TempDir()
	if _, err := a.app.Restore(ctx, app.RestoreOptions{Project: "bobs-proj", Dir: other}, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "src/main.ts"), []byte("alice was here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rr, err := a.app.Push(ctx, other, app.PushOptions{Message: "from alice"}, app.NopReporter{})
	if err != nil || rr.Role != "ctbr" || rr.Submission == nil {
		t.Fatalf("alice contributes to bob's project: %+v %v", rr, err)
	}

	// A server admin is an operator: creator everywhere.
	c.e.createUser("root", true)
	root := c.e.newDev("root")
	root.connectAndLogin(c.e, "root")
	if _, err := root.app.Restore(ctx, app.RestoreOptions{Project: "demo", Dir: root.work}, app.NopReporter{}); err != nil {
		t.Fatal(err)
	}
	root.write("src/main.ts", "operator\n", 0o644)
	pr := root.mustPush(app.PushOptions{Version: "1.0.1"})
	if pr.Role != "ctor" || pr.Snapshot.Version != "1.0.1" {
		t.Fatalf("admin push: %+v", pr)
	}
}

// ---------- the command line ----------

func cliRun(d *dev, color bool, args ...string) (string, string, int) {
	var so, se bytes.Buffer
	rt := &cli.Runtime{Out: &so, Err: &se, In: strings.NewReader(""), App: d.app, Cwd: d.work, Version: "test", ColorOut: color, ColorErr: color}
	code := cli.Execute(ctx, rt, args)
	return so.String(), se.String(), code
}

func TestCommandLineWorkflow(t *testing.T) {
	c := newCrew(t)
	a, b := c.alice, c.bob

	// channels from flags, including --RC
	a.write("src/main.ts", "one\n", 0o644)
	if so, se, code := cliRun(a, false, "push", "--version", "2.0.0", "--RC", "-m", "release candidate"); code != 0 || !strings.Contains(so, "Version: 2.0.0-rc (rc)") {
		t.Fatalf("push --RC (exit %d):\n%s\n%s", code, so, se)
	}
	if _, se, code := cliRun(a, false, "push", "--alpha", "--beta"); code != 1 || !strings.Contains(se, "pick one of") {
		t.Fatalf("two channels (exit %d): %s", code, se)
	}
	if so, _, _ := cliRun(a, false, "snapshots", "list"); !strings.Contains(so, "2.0.0-rc") || !strings.Contains(so, "[rc]") || !strings.Contains(so, "release candidate") {
		t.Fatalf("snapshots list:\n%s", so)
	}

	// duplicate version prints the friendly notice and still pushes
	a.write("src/main.ts", "two\n", 0o644)
	so, se, code := cliRun(a, false, "push", "--version", "2.0.0", "--rc")
	if code != 0 || !strings.Contains(se, "A version like this already exists on the gdrn server, gdrn will make this version 2.0.0-rc-a") ||
		!strings.Contains(se, "use the --force flag") || !strings.Contains(so, "Version: 2.0.0-rc-a") {
		t.Fatalf("duplicate (exit %d):\nstdout:%s\nstderr:%s", code, so, se)
	}
	a.write("src/main.ts", "three\n", 0o644)
	if so, _, code := cliRun(a, false, "push", "--version", "2.0.0", "--rc", "--force"); code != 0 || !strings.Contains(so, "Replaced the earlier 2.0.0-rc. It was kept as bumped #1") {
		t.Fatalf("force (exit %d):\n%s", code, so)
	}
	if so, _, _ := cliRun(a, false, "bumped"); !strings.Contains(so, "2.0.0-rc") || !strings.Contains(so, "gdrn bumped restore") {
		t.Fatalf("bumped:\n%s", so)
	}
	if so, _, code := cliRun(a, false, "bumped", "restore", "1"); code != 0 || !strings.Contains(so, "Restored bumped #1 (2.0.0-rc) as demo@2.0.0-rc-b") {
		t.Fatalf("bumped restore (exit %d):\n%s", code, so)
	}
	if so, _, code := cliRun(a, false, "bumped", "restore", "1"); code == 0 {
		t.Fatalf("restoring twice should fail:\n%s", so)
	}

	// contributor flow on the CLI
	b.write("src/main.ts", "bob's idea\n", 0o644)
	if so, se, code := cliRun(b, false, "push", "-m", "try this"); code != 0 || !strings.Contains(so, "Submitted for review as contribution #1") {
		t.Fatalf("contributor push (exit %d):\n%s\n%s", code, so, se)
	}
	if _, se, code := cliRun(b, false, "push", "--beta"); code != 1 || !strings.Contains(se, "only the creator") {
		t.Fatalf("contributor --beta (exit %d): %s", code, se)
	}
	so, _, _ = cliRun(b, false, "status")
	if !strings.Contains(so, "Role: contributor (ctbr)") {
		t.Fatalf("status for contributor:\n%s", so)
	}
	so, _, _ = cliRun(a, false, "status")
	if !strings.Contains(so, "Role: creator (ctor)") || !strings.Contains(so, "Pending Contributions: 1") {
		t.Fatalf("status for creator:\n%s", so)
	}
	so, _, code = cliRun(a, false, "pending")
	if code != 0 || !strings.Contains(so, "Pending contributions to demo (1)") || !strings.Contains(so, "bob") || !strings.Contains(so, "try this") {
		t.Fatalf("pending (exit %d):\n%s", code, so)
	}
	if so, _, _ := cliRun(b, false, "pending"); !strings.Contains(so, "Your pending contributions to demo (1)") {
		t.Fatalf("pending for the contributor:\n%s", so)
	}
	so, _, code = cliRun(a, false, "pending", "show", "1")
	if code != 0 || !strings.Contains(so, "From:     bob") || !strings.Contains(so, "try this") || !strings.Contains(so, "gdrn push --approve 1") {
		t.Fatalf("pending show (exit %d):\n%s", code, so)
	}
	into := filepath.Join(a.work, "..", "review-copy")
	so, se, code = cliRun(a, false, "pending", "pull", "1", "--into", into)
	if code != 0 || !strings.Contains(so, "gdrn push --approve 1") {
		t.Fatalf("pending pull (exit %d):\n%s\n%s", code, so, se)
	}
	if got, _ := os.ReadFile(filepath.Join(into, "src/main.ts")); string(got) != "bob's idea\n" {
		t.Fatalf("pulled content: %q", got)
	}
	if _, se, code := cliRun(a, false, "pending", "show", "9"); code != 1 || !strings.Contains(se, "no contribution number 9") {
		t.Fatalf("unknown number (exit %d): %s", code, se)
	}
	if so, _, _ := cliRun(a, false, "projects", "list"); !strings.Contains(so, "ctor") {
		t.Fatalf("projects list shows the role:\n%s", so)
	}

	a.write("src/main.ts", "bob's idea\n", 0o644)
	if so, _, code := cliRun(a, false, "push", "--version", "2.1.0", "--approve", "1"); code != 0 || !strings.Contains(so, "Approved contribution #1 from bob") {
		t.Fatalf("approve (exit %d):\n%s", code, so)
	}
	if so, _, _ := cliRun(a, false, "pending"); !strings.Contains(so, "No pending contributions") {
		t.Fatalf("pending after approval:\n%s", so)
	}
	if so, _, _ := cliRun(a, false, "pending", "--all"); !strings.Contains(so, "[approved]") {
		t.Fatalf("pending --all:\n%s", so)
	}
	// dismiss from the CLI
	b.write("src/main.ts", "another\n", 0o644)
	cliRun(b, false, "push", "-m", "second try")
	if so, _, code := cliRun(a, false, "pending", "dismiss", "2", "--yes"); code != 0 || !strings.Contains(so, "Dismissed contribution #2") {
		t.Fatalf("dismiss (exit %d):\n%s", code, so)
	}
	// a contributor cannot use creator tools
	if _, se, code := cliRun(b, false, "bumped"); code != 1 || !strings.Contains(se, "permission denied") {
		t.Fatalf("contributor bumped (exit %d): %s", code, se)
	}
}

func TestConcurrentPushesOfOneVersionGetDistinctSuffixes(t *testing.T) {
	c := newCrew(t)
	a := c.alice
	conn, _ := a.app.Connect(config.Project{})
	base, _ := conn.Client.GetSnapshot(ctx, "demo", "1.0.0")
	manifest := mustManifest(t, conn.Client, base.ID)

	const n = 8
	versions := make(chan string, n)
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			s, err := conn.Client.CreateSnapshot(ctx, "demo", models.CreateSnapshotRequest{
				Version: "1.0.0", ArchiveHash: base.ArchiveHash, Manifest: manifest,
			})
			errs <- err
			versions <- s.Version
		}()
	}
	seen := map[string]bool{"1.0.0": true}
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
		v := <-versions
		if seen[v] {
			t.Fatalf("version %s handed out twice", v)
		}
		seen[v] = true
	}
	list, _ := conn.Client.ListSnapshots(ctx, "demo")
	if len(list) != n+1 {
		t.Fatalf("want %d versions, have %d", n+1, len(list))
	}
}

func TestDeletingAProjectDeletesItsContributionsAndBumpedVersions(t *testing.T) {
	c := newCrew(t)
	a, b := c.alice, c.bob
	b.write("src/main.ts", "b\n", 0o644)
	b.mustPush(app.PushOptions{Message: "x"})
	a.write("src/main.ts", "forced\n", 0o644)
	a.mustPush(app.PushOptions{Version: "1.0.0", Force: true})

	conn, _ := a.app.Connect(config.Project{})
	if err := conn.Client.DeleteProject(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	// A new project with the same name starts clean: no old numbers or entries leak in.
	if _, err := conn.Client.CreateProject(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	p, _ := conn.Client.GetProject(ctx, "demo")
	if subs, _ := conn.Client.ListSubmissions(ctx, p.ID, true); len(subs) != 0 {
		t.Fatalf("old contributions survived: %+v", subs)
	}
	if bumped, _ := conn.Client.ListBumped(ctx, p.ID, true); len(bumped) != 0 {
		t.Fatalf("old bumped versions survived: %+v", bumped)
	}
}
