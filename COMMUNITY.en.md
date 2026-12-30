# KIKI Editor Web 1.2.0-beta.5

[한국어](README.md) · English

KIKI Editor is a Go-based browser editor for direct editing and reviewing changes proposed by language models. Review change blocks and explicitly approve the result to save it to your project.

## Windows x64

1. Extract the ZIP to a new folder and compare the archive SHA-256 with the release checksum list.
2. Run `.\setup.ps1 -Web -Action Install` from the extracted folder.
3. Launch the installed executable with `-gui PROJECT`, then open the session URL printed in the terminal.

Use `-Action Update` for an existing installation and `-Action Rollback` to restore the previous executable.

## Linux amd64

```sh
sha256sum -c --ignore-missing KIKI-Editor-Web-1.2.0-beta.5-SHA256SUMS.txt
mkdir -p kiki-1.2.0-beta.5
tar -xzf KIKI-Editor-Web-1.2.0-beta.5-linux-amd64.tar.gz -C kiki-1.2.0-beta.5
./kiki-1.2.0-beta.5/kiki -gui ./kiki-1.2.0-beta.5/example.txt
```

Extract each update into a separate directory and switch the path you run. Return to the previous directory to roll back the executable. Keep project files and user settings outside versioned package folders.

## Model connection

Set `KIKI_URL` to an OpenAI-compatible Chat Completions endpoint and `KIKI_MODEL` to its model name. Supply `KIKI_KEY` through the environment when required. Check the file selection and proposed diff before approval. Configure your own model and credentials.

## AI code history

Select **AI 질문** during review to ask about a proposed block. Choose a beginner, intermediate or advanced explanation. Each question sends the selected before/after code, up to three recent exchanges and your question to the configured model. Review decisions and approval stay under your control.

Enable **이 프로젝트의 AI 코드 이력 저장** to keep approved blocks, prompts and conversations in your private settings directory. History is off by default. It stores plain text for up to 100 blocks per workspace, 24 questions per block and 8 MiB total. Pending conversations last for the current review session. Use **삭제** to delete a saved thread.

Reopen the file and click the **✦ AI** marker or **AI 이력** to continue. If the file has changed, use the saved diff in the history panel. Local Git projects also show the HEAD revision at approval and recent file commits. Shared servers require the project permission `send_to_model` for model requests.

- **현재 파일** links a saved change to an exact, unique block of lines after code moves. In a project opened as a folder, open a renamed file and confirm the suggested link if the old path has disappeared. A single-file workspace has its own history.
- **프로젝트 검색** searches accessible filenames, prompts, questions and answers. Expand **타임라인** to see the available generation, revision, conversation and save events. Older records have fewer events.
- Use a learning prompt or type a question, then send it. To ask for a change after a reply, type an instruction and select **대화로 수정 제안**. Confirm the file and up to three exchanges. Pending reviews also send the original request and candidate. The new proposal needs fresh review and approval. Only one target file is supported.
- **보관 및 백업** can expire history 7, 30 or 90 days after approval. Expiration runs on access and when changing the setting. By default there is no time limit. Export only the accessible files’ history. A plain-text JSON backup can include private code. Store it outside source control. Detection of sensitive text is best effort. Enable history before importing. Restore skips duplicate and expired records and never restores approval or overwrites project files. The backup limit is 7 MiB.

Back up your projects and settings before rolling back. Writing history in beta.3 can discard timeline events and retention settings introduced in beta.4.

### Shared local history in the beta.5 release

Open the **same project folder** with the same user and settings directory in Web, Desktop and ke. Opening one file directly creates a separate workspace. Enable history to persist approved changes. Pending conversations stay in the review session.

In Web and Desktop, open **AI 이력** or press Ctrl+Shift+H. Refresh to see other clients’ replies. Each new answer identifies the client and explanation level. If another window updated the conversation first, refresh and ask again. To move between operating systems, export JSON under **보관 및 백업**, enable history in the destination project and import the backup there. Keep this plain-text file outside source control. An import never modifies source files or grants approval.

Back up your projects and settings before rollback. Older versions can discard client labels and the preferred explanation level when writing history.
