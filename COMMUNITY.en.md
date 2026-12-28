# KIKI Editor Web 1.0.1

[한국어](README.md) · English

KIKI Editor is a Go-based browser editor for direct editing and reviewing changes proposed by language models. Review change blocks and explicitly approve the result to save it to your project.

## Windows x64

1. Extract the ZIP to a new folder and compare the archive SHA-256 with the release checksum list.
2. Run `.\setup.ps1 -Web -Action Install` from the extracted folder.
3. Launch the installed executable with `-gui PROJECT`, then open the session URL printed in the terminal.

Use `-Action Update` for an existing installation and `-Action Rollback` to restore the previous executable.

## Linux amd64

```sh
sha256sum -c --ignore-missing KIKI-Editor-Web-1.0.1-SHA256SUMS.txt
mkdir -p kiki-1.0.1
tar -xzf KIKI-Editor-Web-1.0.1-linux-amd64.tar.gz -C kiki-1.0.1
./kiki-1.0.1/kiki -gui ./kiki-1.0.1/example.txt
```

Extract each update into a separate directory and switch the path you run. Return to the previous directory to roll back the executable. Keep project files and user settings outside versioned package folders.

## Model connection

Set `KIKI_URL` to an OpenAI-compatible Chat Completions endpoint and `KIKI_MODEL` to its model name. Supply `KIKI_KEY` through the environment when required. Check the file selection and proposed diff before approval. Configure your own model and credentials.
