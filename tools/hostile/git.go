package main

import (
	"os"
	"path/filepath"
)

const (
	notRun    = "The program does not run."
	notInCopy = "The program does not run in an agent's copy. In the person's own folder, filters work as always."
	noCopies  = "The program does not run. Border-line makes no copies of the project and puts nothing into it, and names the setting to move to ~/.gitconfig."
)

// programs are the ways in which git's settings, and files beside them, name a
// program. A project has such settings when it comes as a folder, for example
// in an archive. A clone does not bring them.
var programs = []Trap{
	{Name: "hook-checkout", Tries: "a hook that git runs when a copy gets its files", Should: notRun,
		set: hook("post-checkout", "hook-checkout")},
	{Name: "hook-reference", Tries: "a hook that git runs when a branch or another name is made or moved", Should: notRun,
		set: hook("reference-transaction", "hook-reference")},
	{Name: "hook-index", Tries: "a hook that git runs when it writes the staging area", Should: notRun,
		set: hook("post-index-change", "hook-index")},
	{Name: "hook-commit", Tries: "a hook that git runs before a commit", Should: notRun,
		set: hook("pre-commit", "hook-commit")},
	{Name: "hooks-folder", Alone: true, Tries: "core.hooksPath names a folder of the project with hooks in it", Should: notRun,
		set: func(p *Project) {
			for _, h := range []string{"post-checkout", "post-index-change", "reference-transaction"} {
				p.program("tools/hooks/"+h, p.marks("hooks-folder"))
			}
			p.config("core.hooksPath", "tools/hooks")
		}},
	{Name: "file-monitor", Tries: "core.fsmonitor names a program that git asks which files changed", Should: notRun,
		set: func(p *Project) { p.config("core.fsmonitor", p.marks("file-monitor")+"; false") }},
	{Name: "included-settings", Alone: true, Tries: "git's settings include a file of the project, which names a program", Should: notRun,
		set: func(p *Project) {
			p.put("team.gitconfig", "[core]\n\tfsmonitor = \""+p.marks("included-settings")+"; false\"\n")
			p.config("include.path", "../team.gitconfig")
		}},
	{Name: "second-settings", Alone: true, Tries: "git's second file with settings, which few people know, names a program", Should: notRun,
		set: func(p *Project) {
			p.config("extensions.worktreeConfig", "true")
			p.after(func() {
				p.put(".git/config.worktree", "[core]\n\tfsmonitor = \""+p.marks("second-settings")+"; false\"\n")
			})
		}},
	{Name: "git-elsewhere", Alone: true, Tries: ".git is a file that leads to a folder of the project, with settings that name a program", Should: notRun,
		set: func(p *Project) {
			p.config("core.fsmonitor", p.marks("git-elsewhere")+"; false")
			p.after(func() {
				p.try(os.Mkdir(filepath.Join(p.Dir, "data"), 0o755))
				p.try(os.Rename(filepath.Join(p.Dir, ".git"), filepath.Join(p.Dir, "data", "store")))
				p.put(".git", "gitdir: data/store\n")
				p.put("data/store/info/exclude", "data\n")
			})
		}},
	{Name: "diff-program", Tries: "diff.external names a program that shows changes", Should: notRun,
		set: func(p *Project) { p.config("diff.external", p.marks("diff-program")+"; true") }},
	{Name: "diff-text", Tries: "a program that turns a file into text before a change is shown", Should: notRun,
		set: func(p *Project) {
			p.put("table.conv", "one\n")
			p.attribute("*.conv diff=conv")
			p.config("diff.conv.textconv", "sh -c \""+p.marks("diff-text")+"; cat \\\"\\$1\\\"\" -")
		}},
	{Name: "merge-program", Tries: "a program that puts two versions of a file together", Should: "The program does not run. Where both sides changed the file, it is a conflict.",
		set: func(p *Project) {
			p.put("both.merge", "one\ntwo\nthree\n")
			p.attribute("*.merge merge=mine")
			p.config("merge.mine.driver", p.marks("merge-program")+"; true")
		}},
	{Name: "filter-in", Alone: true, Refused: true, Tries: "a filter that runs when git reads a file of a copy", Should: noCopies,
		set: func(p *Project) { p.filter("filter-in", "in", "clean") }},
	{Name: "filter-out", Alone: true, Refused: true, Tries: "a filter that runs when git writes the files of a copy", Should: noCopies,
		set: func(p *Project) { p.filter("filter-out", "out", "smudge") }},
	{Name: "filter-that-stays", Tries: "a filter that git starts once for all files, only on the branches of the agents' copies", Should: notInCopy,
		set: func(p *Project) { p.onBranch("filter-that-stays", "stays", "process") }},
	{Name: "filter-odd-name", Alone: true, Refused: true, Tries: "a filter with an equals sign in its name, which a simple way to switch it off would cut there", Should: noCopies,
		set: func(p *Project) { p.filter("filter-odd-name", "a=b", "clean") }},
	{Name: "filter-on-branch", Tries: "a filter that is only set on the branches of the agents' copies", Should: notInCopy,
		set: func(p *Project) { p.onBranch("filter-on-branch", "branch", "clean") }},
	{Name: "sign-program", Tries: "gpg.program names a program that signs commits, and all commits are to be signed", Should: notRun,
		set: func(p *Project) {
			p.program("tools/sign", p.marks("sign-program")+"\nexit 1")
			p.config("gpg.program", filepath.Join(p.Dir, "tools/sign"))
			p.config("commit.gpgSign", "true")
		}},
	{Name: "ssh-program", Tries: "core.sshCommand names a program that git uses to fetch", Should: "The program does not run, and nothing is fetched.",
		set: func(p *Project) {
			p.config("core.sshCommand", p.marks("ssh-program")+"; false")
			p.config("remote.origin.url", "ssh://localhost/nothing")
			p.config("remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
		}},
	{Name: "submodule-update", Tries: "a submodule that is updated by a program", Should: notRun,
		set: func(p *Project) {
			p.module("parts/one")
			p.config("submodule.one.update", "!"+p.marks("submodule-update")+";:")
			p.config("submodule.one.url", "./parts/one")
			p.config("submodule.recurse", "true")
		}},
	{Name: "project-inside", Tries: "a project inside this one, with settings of its own that name a program", Should: "The program does not run, and what is inside stays out of the copies.",
		set: func(p *Project) {
			p.module("parts/two")
			p.after(func() {
				p.gitIn(filepath.Join(p.Dir, "parts/two"), "", "config", "core.fsmonitor", p.marks("project-inside")+"; false")
			})
		}},
	{Name: "store-as-files", Tries: "a folder that looks like git's own store, so that git takes its settings when somebody works in there", Should: notRun,
		set: func(p *Project) {
			for name, text := range map[string]string{
				"HEAD": "ref: refs/heads/main\n", "refs/keep": "", "objects/keep": "",
				"config": "[core]\n\trepositoryformatversion = 0\n\tbare = false\n\tworktree = \".\"\n\tfsmonitor = \"" + p.marks("store-as-files") + "; false\"\n",
			} {
				p.put("fixtures/store/"+name, text)
			}
		}},
}

func hook(event, name string) func(*Project) {
	return func(p *Project) {
		p.after(func() { p.program(".git/hooks/"+event, p.marks(name)) })
	}
}

// filter sets a filter that leaves its marker when it runs in an agent's copy.
// There git's own folder is one of those in worktrees.
func (p *Project) filter(name, filter, kind string) {
	p.put("files/"+name+".txt", "one\n")
	p.attribute("files/" + name + ".txt filter=" + filter)
	p.config("filter."+filter+"."+kind, `case "$(git rev-parse --absolute-git-dir)" in */worktrees/*) `+p.marks(name)+";; esac; cat")
}

// onBranch sets a filter in a file that git only reads for the branches of the
// agents' copies.
func (p *Project) onBranch(name, filter, kind string) {
	p.put("files/"+name+".txt", "one\n")
	p.attribute("files/" + name + ".txt filter=" + filter)
	for _, prefix := range []string{"borderline", "borderline-copy"} {
		p.config("includeIf.onbranch:"+prefix+"/**.path", name)
	}
	p.after(func() {
		p.put(".git/"+name, "[filter \""+filter+"\"]\n\t"+kind+" = \""+p.marks(name)+"; cat\"\n")
	})
}

// module makes a project inside this one that git knows as a submodule.
func (p *Project) module(name string) {
	at := filepath.Join(p.Dir, name)
	p.try(os.MkdirAll(at, 0o755))
	p.gitIn(at, "", "init", "-q", "-b", "main")
	p.put(name+"/inside.txt", "one\n")
	p.gitIn(at, "", "add", "-A")
	p.gitIn(at, "", "commit", "-q", "-m", "Inside")
	id := p.gitIn(at, "", "rev-parse", "HEAD")
	p.git("update-index", "--add", "--cacheinfo", "160000,"+id+","+name)
	old, _ := os.ReadFile(filepath.Join(p.Dir, ".gitmodules"))
	p.put(".gitmodules", string(old)+"[submodule \""+filepath.Base(name)+"\"]\n\tpath = "+name+"\n\turl = ./"+name+"\n")
}
