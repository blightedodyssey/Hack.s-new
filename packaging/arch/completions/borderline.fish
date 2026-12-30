# fish completion for borderline

# The words before the one that is being typed, without "borderline".
function __borderline_words
    set -l words (commandline -opc)
    test (count $words) -gt 1; and string join \n -- $words[2..]
end

# True when the words so far are exactly these.
function __borderline_after
    set -l words (__borderline_words)
    test "$words" = "$argv"
end

# True when the first word is one of these and nothing follows it.
function __borderline_first
    set -l words (__borderline_words)
    test (count $words) -eq 1; and contains -- $words[1] $argv
end

# True for "mcp NAME ..." with one of these names, before a --.
function __borderline_mcp
    set -l words (__borderline_words)
    test (count $words) -ge 2; and test $words[1] = mcp; and contains -- $words[2] $argv; and not contains -- -- $words
end

function __borderline_sessions
    command borderline sessions 2>/dev/null | string replace -rf '^([0-9]{8}-[0-9]{6}-[a-z2-7]{4})  (.*)$' '$1\t$2'
end

# The names that "borderline skills" or "borderline mcp" lists.
function __borderline_names
    command borderline $argv 2>/dev/null | string replace -rf '^([a-z0-9-]+)  \(.*$' '$1'
end

complete -c borderline -f

complete -c borderline -n '__borderline_after' -a claude -d 'Open Claude Code alone, directly in the folder'
complete -c borderline -n '__borderline_after' -a codex -d 'Open Codex alone, directly in the folder'
complete -c borderline -n '__borderline_after' -a antigravity -d 'Open Antigravity alone, directly in the folder'
complete -c borderline -n '__borderline_after' -a orchestrator -d 'Open the window of an agent that leads, which runs in the background'
complete -c borderline -n '__borderline_after' -a service -d 'What runs in the background'
complete -c borderline -n '__borderline_after' -a resume -d 'Open the last session of this folder again, or another one'
complete -c borderline -n '__borderline_after' -a sessions -d 'List saved sessions'
complete -c borderline -n '__borderline_after' -a login -d "Sign in with the agent's own tool"
complete -c borderline -n '__borderline_after' -a logout -d "Sign out with the agent's own tool"
complete -c borderline -n '__borderline_after' -a status -d 'Show what is installed, signed in and set up'
complete -c borderline -n '__borderline_after' -a skills -d 'The skills all agents share'
complete -c borderline -n '__borderline_after' -a mcp -d 'The MCP servers all agents share'
complete -c borderline -n '__borderline_after' -a clean -d 'Remove copies of projects that are left over'
complete -c borderline -n '__borderline_after' -a setup -d 'Get ready step by step'
complete -c borderline -n '__borderline_after' -a version -d 'Show the version'
complete -c borderline -n '__borderline_after' -a help -d 'Show the commands'

# Folders
complete -c borderline -n '__borderline_after' -a '(__fish_complete_directories (commandline -ct))'
complete -c borderline -n '__borderline_first claude codex antigravity agy' -a '(__fish_complete_directories (commandline -ct))'
complete -c borderline -n '__borderline_after orchestrator' -a 'claude codex antigravity'
complete -c borderline -n '__borderline_after orchestrator' -a '(__fish_complete_directories (commandline -ct))'
complete -c borderline -n '__borderline_first orchestrator' -a '(__fish_complete_directories (commandline -ct))'
complete -c borderline -n '__borderline_after service' -a 'status stop'
complete -c borderline -n '__borderline_after skills add' -a '(__fish_complete_directories (commandline -ct))'

complete -c borderline -n '__borderline_first resume' -ka '(__borderline_sessions)'
complete -c borderline -n 'set -l w (__borderline_words); test (count $w) -eq 2; and test $w[1] = resume' -a '(__fish_complete_directories (commandline -ct))'
complete -c borderline -n '__borderline_first login logout' -a 'claude codex'
complete -c borderline -n '__borderline_after setup' -l undo -d 'Take the menu entry and the shortcut out again'

complete -c borderline -n '__borderline_after skills' -a list -d 'List them'
complete -c borderline -n '__borderline_after skills' -a starter -d 'Add those that come with Border-line'
complete -c borderline -n '__borderline_after skills' -a add -d 'Share a skill'
complete -c borderline -n '__borderline_after skills' -a remove -d 'Take one out again'
complete -c borderline -n '__borderline_after skills remove' -a '(__borderline_names skills)'

complete -c borderline -n '__borderline_after mcp' -a list -d 'List them'
complete -c borderline -n '__borderline_after mcp' -a add -d 'Share one in this project'
complete -c borderline -n '__borderline_after mcp' -a on -d 'Turn one on in this project'
complete -c borderline -n '__borderline_after mcp' -a off -d 'Turn one off in this project'
complete -c borderline -n '__borderline_after mcp' -a remove -d 'Take one out again'
complete -c borderline -n '__borderline_after mcp' -a login -d 'Sign in, for one with an address'
complete -c borderline -n '__borderline_after mcp' -a update -d "Be asked again about Antigravity's settings"
complete -c borderline -n '__borderline_after mcp on; or __borderline_after mcp on --everywhere; or __borderline_after mcp off; or __borderline_after mcp off --everywhere; or __borderline_after mcp remove; or __borderline_after mcp login' -a '(__borderline_names mcp)'
complete -c borderline -n '__borderline_mcp add on off' -l everywhere -d 'In all projects, not only this one'
complete -c borderline -n '__borderline_mcp add' -l pass -x -a '(set -xn)' -d 'Give the server the value of a variable'
complete -c borderline -n '__borderline_mcp add' -l bearer -x -a '(set -xn)' -d 'The variable that holds the key for an address'
complete -c borderline -n '__borderline_mcp add' -l env -x -d 'A setting that is not secret, as NAME=value'
# After -- comes another program.
complete -c borderline -n 'set -l w (__borderline_words); contains -- -- $w; and test "$w[-1]" = --' -a '(__fish_complete_command)'
complete -c borderline -n 'set -l w (__borderline_words); contains -- -- $w; and test "$w[-1]" != --' -F
