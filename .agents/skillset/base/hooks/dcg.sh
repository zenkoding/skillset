#!/bin/sh
# PreToolUse hook: run destructive_command_guard on the pending shell command
# when dcg is installed; allow the command when it is not.
command -v dcg >/dev/null 2>&1 && exec dcg
exit 0
