#!/usr/bin/env bash
# Prepares the home of an agent account: a fake tool that looks signed in, and a project.
set -euo pipefail
mkdir -p ~/.vibe ~/trial ~/work/demo
echo 'MISTRAL_API_KEY=placeholder' >~/.vibe/.env
printf 'active_model = "trial-model"\n\n[[models]]\nname = "trial-model"\nprovider = "mistral"\nalias = "trial-model"\n' >~/.vibe/config.toml
echo "a file of $(id -un)" >~/work/notes.txt
git -C ~/work/demo init --quiet
git -C ~/work/demo -c user.name=trial -c user.email=trial@example.test commit --quiet --allow-empty -m init
