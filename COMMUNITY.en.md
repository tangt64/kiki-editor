# KIKI Editor Web 1.2.0-beta.3

[한국어](README.md) · English

KIKI Editor is a Go-based browser editor for direct editing and reviewing changes proposed by language models. Review change blocks and explicitly approve the result to save it to your project.

## Windows x64

1. Extract the ZIP to a new folder and compare the archive SHA-256 with the release checksum list.
2. Run `.\setup.ps1 -Web -Action Install` from the extracted folder.
3. Launch the installed executable with `-gui PROJECT`, then open the session URL printed in the terminal.

Use `-Action Update` for an existing installation and `-Action Rollback` to restore the previous executable.

## Linux amd64

```sh
sha256sum -c --ignore-missing KIKI-Editor-Web-1.2.0-beta.3-SHA256SUMS.txt
mkdir -p kiki-1.2.0-beta.3
tar -xzf KIKI-Editor-Web-1.2.0-beta.3-linux-amd64.tar.gz -C kiki-1.2.0-beta.3
./kiki-1.2.0-beta.3/kiki -gui ./kiki-1.2.0-beta.3/example.txt
```

Extract each update into a separate directory and switch the path you run. Return to the previous directory to roll back the executable. Keep project files and user settings outside versioned package folders.

## Model connection

Set `KIKI_URL` to an OpenAI-compatible Chat Completions endpoint and `KIKI_MODEL` to its model name. Supply `KIKI_KEY` through the environment when required. Check the file selection and proposed diff before approval. Configure your own model and credentials.

## AI code history

Select **AI 질문** during review to ask about a proposed block. Choose a beginner, intermediate or advanced explanation. Each question sends the selected before/after code, up to three recent exchanges and your question to the configured model. Review decisions and approval stay under your control.

Enable **이 프로젝트의 AI 코드 이력 저장** to keep approved blocks, prompts and conversations in your private settings directory. History is off by default. It stores plain text for up to 100 blocks per workspace, 24 questions per block and 8 MiB total. Pending conversations last for the current review session. Use **삭제** to delete a saved thread.

Reopen the file and click the **✦ AI** marker or **AI 이력** to continue. If the file has changed, use the saved diff in the history panel. Local Git projects also show the HEAD revision at approval and recent file commits. Shared servers require the project permission `send_to_model` for model requests.
