# Speech-to-Text GNOME Extension

**GPU-accelerated voice typing for your entire desktop**

Transform speech into text anywhere on your system with a single keystroke. This GNOME Shell extension provides real-time, GPU-accelerated speech-to-text transcription using OpenAI's Whisper model, with optional AI enhancement via Claude Code.

---

## Table of Contents

- [Overview](#overview)
- [Features](#features)
- [Prerequisites](#prerequisites)
- [Installation](#installation)
- [Configuration](#configuration)
- [Usage](#usage)
- [Claude Code Post-Processing](#claude-code-post-processing)
- [Icon Reference](#icon-reference)
- [Troubleshooting](#troubleshooting)
- [Architecture](#architecture)

---

## Overview

The Speech-to-Text extension adds system-wide voice input to Fedora. Press **Insert** to start recording, speak naturally, and your words appear as text automatically.

**What makes this special:**

- **GPU Acceleration**: Uses CUDA for fast transcription (falls back to CPU if needed)
- **Real-time Streaming**: Optional instant transcription while you speak
- **AI Enhancement**: Optional Claude Code post-processing for professional formatting
- **Works Everywhere**: Any application, any text field
- **Privacy-Focused**: All processing happens locally on your machine

---

## Features

### Core Capabilities

- ⚡ **GPU-accelerated transcription** with faster-whisper (NVIDIA CUDA)
- 🎯 **Two transcription modes**:
  - **Batch mode** (default): Fast, accurate transcription after you stop speaking
  - **Streaming mode**: Real-time transcription while you speak (experimental)
- 🎤 **Configurable models**: tiny, base, small, medium, large-v3 (trade speed for accuracy)
- 🌍 **Language-specific transcription**: Force language or auto-detect
- 🤖 **Claude Code integration**: Optional AI post-processing for professional text
- ⌨️ **Auto-paste**: Text types automatically at cursor position
- 🔔 **Visual feedback**: Status icons and desktop notifications

### Processing Modes

1. **Raw transcription** (default): Direct Whisper output
2. **Corporate mode** 🤖: Professional formatting via Claude Code
3. **Natural mode** 💬: Casual cleanup via Claude Code

---

## Prerequisites

### Required

- **Fedora 44** (this branch)
- **Active internet** for initial model downloads (cached afterwards)

### Recommended

- **NVIDIA GPU** with CUDA support (GTX 10-series or newer), with drivers installed via
  `play-nvidia.yml`

A GPU is not strictly required: `_wsi-faster-whisper-transcribe.py` catches the CUDA
initialisation failure and falls back to CPU (`int8`) automatically. Transcription is
considerably slower that way, but it works.

### Hardware Recommendations

- **Minimum**: GTX 1050 Ti (2GB VRAM) - use tiny/base models
- **Recommended**: RTX 2060 (6GB VRAM) - use small/medium models
- **Optimal**: RTX 3060+ (12GB VRAM) - use large models

### Disk Space

- Model cache: ~41MB (`tiny.en`) to ~3GB (`large-v2` / `large-v3`)
- RealtimeSTT dependencies: ~2GB on first install (PyTorch, etc.)
- Temporary audio files: ~10MB per recording

---

## Installation

### Step 1: Install NVIDIA Drivers (if not already done)

```bash
cd ~/Projects/fedora-desktop
./playbooks/imports/optional/hardware-specific/play-nvidia.yml
```

Reboot after driver installation to ensure CUDA is available.

### Step 2: Install Speech-to-Text Extension

```bash
cd ~/Projects/fedora-desktop
./playbooks/imports/optional/common/play-speech-to-text.yml
```

**Installation time**: 5-15 minutes on first run

- System packages: ~1 minute
- faster-whisper + CUDA libraries: ~2 minutes
- RealtimeSTT (streaming mode): **5-15 minutes** (large PyTorch download)
- Extension deployment: ~10 seconds

**What gets installed:**

- System packages: sox, ydotool, wl-clipboard, zenity, wev
- Python packages: faster-whisper, RealtimeSTT, nvidia-cublas-cu12, nvidia-cudnn-cu12
- GNOME extension: `~/.local/share/gnome-shell/extensions/speech-to-text@fedora-desktop/`
- Scripts: `wsi`, `wsi-stream`, `_wsi-claude-process` in `~/.local/bin/`
- Prompt templates: `~/.config/speech-to-text/claude-prompt-*.txt`

### Step 3: Enable Extension

The extension is enabled automatically during installation. If you need to manually enable it:

```bash
gnome-extensions enable speech-to-text@fedora-desktop
```

Verify it's running:

```bash
gnome-extensions list --enabled | grep speech-to-text
```

---

## Configuration

### Model Size Selection

Choose the model in **Settings... → Transcription → Whisper Model** (only downloaded
models are listed, meaning a cache snapshot holds the weights, `model.bin`; **Manage
Whisper Models...** downloads them). **The model you dictate with is not downloaded for
you**: the model that
suits one machine does not suit every machine, so download at least one with **Manage
Whisper Models...** before the first recording. The default, `auto`, is decided at each
recording by `~/.local/bin/_wsi-resolve-model`, and is the one to download unless you
want another. `wsi-model-manager --download-auto` downloads `auto`'s pick for each mode
(and the live preview models below) without the TUI or any prompt, and fails unless the
weights are then on disk:

| Machine      | English                         | Other languages or detection    |
| ------------ | ------------------------------- | ------------------------------- |
| NVIDIA GPU   | `distil-large-v3.5`             | `large-v3-turbo`                |
| No GPU (CPU) | `small` batch, `base` streaming | `small` batch, `base` streaming |

A recording whose model is not downloaded does not start, and nothing is fetched behind
your back: the notification says which model is missing (or that none is downloaded)
and to download it in **Manage Whisper Models...** (about 1.5 GB for either GPU
choice). On a machine with an NVIDIA GPU that CUDA cannot use (a broken CUDA or
cuDNN install), `auto` stops with an error rather than quietly using the CPU model. An
English-only model with another language set is refused with an error,
not transcribed as English. `distil-large-v3.5` is handed to faster-whisper as its
Hugging Face repo, `distil-whisper/distil-large-v3.5-ct2`: faster-whisper 1.2.1 knows
the short name, but 1.1.1 (pinned by older RealtimeSTT releases) does not. Article mode
uses the warm server's model, like streaming server mode.

The one download the play does make is the **live preview model**: streaming mode's
standard and pre-buffer startups show the words as you speak with a second, small model
beside the selected one, `tiny.en` for English and `tiny` for other languages or
detection (`_wsi-resolve-model --realtime`). They are the same on every machine and 75 MB
each, so play-speech-to-text.yml downloads both (`wsi-model-manager --download-realtime`),
and fails if it cannot. If one is removed in the manager, streaming says so and does not
start until it is downloaded again.

`stt_model` and `stt_language` in the host variables are only the defaults of
`faster-whisper-transcribe` when you run that script by hand; the recorders always pass
the model and language from Settings:

```yaml
# File: environment/localhost/host_vars/localhost.yml
stt_model: small  # Default
# Language: 'en' (English), 'es' (Spanish), etc. or '' for auto-detect
stt_language: en  # Default
```

**Model comparison:**

The models and notes are `_whisperModels` in
`extensions/speech-to-text@fedora-desktop/extension.js`; the download sizes are
`SIZE_MB` in `_wsi-resolve-model`, the figures the model manager shows (a test checks
these tables against it).
**Multilingual:**

| Model            | Size   | Notes                      |
| ---------------- | ------ | -------------------------- |
| `auto`           | varies | See the table above        |
| `tiny`           | 75 MB  | Fastest, basic accuracy    |
| `base`           | 142 MB | Fast, good accuracy        |
| `small`          | 464 MB | Balanced speed/accuracy    |
| `medium`         | 1.4 GB | Slow, great accuracy       |
| `large-v2`       | 2.9 GB | Very high accuracy         |
| `large-v3`       | 2.9 GB | Best quality               |
| `large-v3-turbo` | 1.5 GB | Distilled, fast + accurate |

**English-only** (no multilingual capability):

| Model               | Size   | Notes                                         |
| ------------------- | ------ | --------------------------------------------- |
| `tiny.en`           | 75 MB  | Fastest, English only                         |
| `base.en`           | 141 MB | Fast, good accuracy, English only             |
| `small.en`          | 464 MB | Balanced, English only                        |
| `medium.en`         | 1.4 GB | Great accuracy, English only                  |
| `distil-large-v3.5` | 1.4 GB | Fewer errors than Turbo, faster, English only |

A model change applies from the next recording; in Server mode, from the next server
start. Models are cached in `~/.cache/huggingface/hub/` and shared between batch and streaming modes.

### Language Configuration

Choose the language in **Settings... → Transcription → Language**: "System default"
uses your desktop locale (`en_GB.UTF-8` gives `en`), or "English". For another code, or
`""` for language detection (slower and less accurate), set the key directly:

```bash
gsettings --schemadir ~/.local/share/gnome-shell/extensions/speech-to-text@fedora-desktop/schemas \
    set org.gnome.shell.extensions.speech-to-text language 'de'
```

`wsi` run by hand without `--language` uses the same setting.

### Streaming Mode Setup

Enable real-time transcription in extension settings:

1. Click the extension icon in the top bar → **Settings...**
2. Under **Streaming Mode**, enable the **"Streaming mode"** switch

**First-time streaming setup:**

- Downloads large dependencies (~2GB PyTorch)
- May take 5-15 minutes
- Subsequent uses are instant

### Keeping the Server Warm

In streaming **Server mode** a background server (`_wsi-stream-server`) keeps the model
loaded, so a recording starts at once. The first Insert after the server has stopped
waits for it to start and load the model. Two settings under **Settings... → Streaming
Mode** control that:

- **Server idle timeout (minutes)** (`server-idle-timeout-minutes`, default 20, 0 =
  never): the server shuts down after this long without a recording. It is passed when
  the server starts, so a change applies from the next start.
- **Start the server at login** (`server-start-at-login`, default off): the user unit
  `wsi-stream-server-at-login.service` starts the server when you log in, so the first
  recording of the session is warm. It acts only when streaming mode is on with Startup
  mode "Server"; otherwise it starts nothing. The playbook enables the unit on every
  host, so the switch needs no playbook run; it applies from the next login.

At most one server runs at a time. A server holds an exclusive lock on its PID file
(`$XDG_RUNTIME_DIR/wsi-stream-server.pid`) for as long as it lives, and a second server
that cannot take the lock exits at once; a file left behind without the lock does not
block a start. An Insert while a server is still loading waits for it (up to 45 s), and
the login unit starts nothing if a server already holds the lock. The unit never restarts the server: after
the idle timeout, or after a playbook run that updated the scripts (which stops the
server), the next Insert starts it again. With both settings on (0 and at login) the
server stays warm until logout. What the unit did at login:

```bash
journalctl --user -u wsi-stream-server-at-login.service -b --no-pager | cat
```

### Recording Limits

Each mode stops itself; the panel shows the elapsed time (`1:42`) on a red badge, red
like the recording microphone (green only ever means a delivered result).

| Mode                                 | Stops at                                                                     |
| ------------------------------------ | ---------------------------------------------------------------------------- |
| Batch (`wsi`)                        | 30 s                                                                         |
| Streaming: standard, pre-buffer      | 120 s (`wsi-stream --timeout`)                                               |
| Streaming: server, continuous off    | 120 s, the same cap                                                          |
| Streaming: server, continuous **on** | Insert; or **Stop after silence** / **Maximum length** (Settings), see below |
| Article mode (**Create Article...**) | its window's Stop, or the same **Stop after silence** / **Maximum length**   |

None of these auto-stops on a pause in speech, except continuous dictation's no-speech
stop.

### Continuous Dictation

For dictating at length. In streaming **Server mode**, turn on **Settings... → Continuous
Dictation → Continuous dictation** (`continuous-dictation`, default off while it is new;
read at each recording, no logout). The server cuts your speech at natural pauses into
segments of at most 28 s, transcribes each with the selected model while you keep
talking, and pastes the whole text once when you press Insert. The panel shows the
elapsed time and, after a dot, how many segments are still waiting (`3:42 ·2`); amber
means transcription is slower than your speech.

To see the text arrive as you speak, set **Paste while dictating, every (seconds)**
(`dictation-paste-interval-seconds`, default 0 = once at stop), for example to 120.
Each paste then holds the phrases finished since the last one, and Enter follows only
the last paste, at stop. Nothing is lost by pasting early: each phrase is transcribed
once, when you pause, and never revised. Claude post-processing still pastes once at
stop, because it needs the whole text.

### Where The Text Is Pasted

The text goes into the window that was focused when you pressed Insert, in batch and
streaming mode alike, and with Claude post-processing. While a dictation can still paste,
that window has an outline in the colour of the panel state: red while recording, amber
once you press Insert to stop and while transcribing, purple while Claude post-processes. If focus has moved by the time of a paste (a stray click,
a window that grabbed focus), the panel gives that window focus back, switching
workspace if need be, and the text is pasted once it has kept focus for half a second.
There is no way to move the target during a dictation. If that window was closed, or does
not get focus back within about 2 s, nothing is pasted: the text not yet pasted goes on
the clipboard and a notification says so.

After a paste that needed focus given back, the Enter waits 1 s, and the panel checks
focus once more just before it. Focus lost again is given back the same way, and the Enter
goes once the window has kept it. If the window was closed, or would not take focus back,
no Enter (or save) is pressed, the recording ends in error, and a notification that stays
says the text was pasted but not sent. A window that kept focus throughout is pasted and
sent with no added wait.

The paste key is chosen at each paste, for that window:

- an app in **Apps using Ctrl+V** (`paste-ctrl-v-apps`) gets Ctrl+V;
- a terminal gets Ctrl+Shift+V. A terminal is an app whose desktop entry lists the
  `TerminalEmulator` category, which kitty, Ptyxis and GNOME Terminal all do;
- any other app gets **Paste shortcut for other apps** (`paste-default-mode`, Ctrl+V by
  default, which is what GTK, Qt, Electron and browsers bind).

**Apps to save after pasting** (`paste-save-apps`, empty by default) gets Ctrl+S after
each paste, for example `org.gnome.TextEditor`. It is never sent to a terminal, where
Ctrl+S freezes the screen until Ctrl+Q. With **Debug logging** on, each paste's line in
`debug.log` names the window class to put in either list.

**Paste rules** set other keys for an app, in batch and streaming mode alike. For example,
a chat app that sends a message on Ctrl+Enter, where a plain Enter only adds a line. They live
in `~/.config/speech-to-text/paste-rules.json`, an ordered list, and the first rule whose
`app` (a regular expression on the window class) matches decides:

```json
[
  {"app": "^org\\.lightning_matrix\\.Lightning$", "send_keys": "Ctrl+Enter"},
  {"app": "^org\\.gnome\\.TextEditor$", "paste_keys": "Ctrl+V", "send_keys": "Enter Ctrl+S"}
]
```

- `paste_keys` replaces the paste key; `send_keys` replaces the Enter and the save after
  it, and `none` sends nothing. Leave either out to keep its default.
- A key combination is names joined by `+`, modifiers first (`Ctrl`, `Shift`, `Alt`,
  `Super`, then one of `A`-`Z`, `0`-`9`, `Enter`, `Tab`, `Space`, `Insert`, `Escape`,
  `Backspace`, `Delete`); several are separated by spaces and pressed in turn.
- **Auto Enter After Paste** off still sends nothing after the paste.
- An app no rule matches is pasted as above. No file means no rules.
- The play installs the file from `files/home/.config/speech-to-text/paste-rules.json` and
  replaces it on every run. That file holds the Lightning rule above, because the teamchat
  Lightning look sets Enter to add a line. To add a rule, edit the tracked file and run the
  play again; a hand edit is overwritten. The play then asks `wsi --paste-rule` whether
  Lightning gets its rule, and fails if it does not.
- The file is checked when a recording starts. A mistake stops it before it records, with
  an error naming the rule and what is wrong. Streaming mode reads the file again at each
  paste, so an edit during a dictation counts from its next paste. `wsi --paste-rule <window class>` shows what
  a window would get, and `wsi --paste-rule ''` checks the file.

The recording also stops by itself, transcribes and pastes, and a notification that
stays until dismissed says why:

- **Stop after silence** (`silence-autostop-seconds`, default 120 s, 0 = never);
- **Maximum length** (`max-recording-minutes`, default 60); the panel counts down its
  last minute.

With continuous dictation off, server mode records the whole clip (up to the 120 s cap)
and transcribes it once at stop with the selected model; no speech detection runs, and
reaching the cap shows the usual short notification. If the speech detector continuous
dictation needs cannot be used with the installed faster-whisper, a continuous recording
refuses to start and says why; turning the setting off still records.

If anything fails (a segment cannot be transcribed, the microphone disappears,
transcription falls more than 120 s behind, the final segments do not finish in time),
the dictation stops at once and **nothing more is pasted**: the text so far not already
pasted while dictating is put on the clipboard (Ctrl+V), the audio not yet transcribed is kept as WAV files, and a
notification that stays until dismissed names the folder. While a dictation runs, its
text is also written line by line to `$XDG_RUNTIME_DIR/wsi-dictation/session-*/journal.jsonl`
(cleared at logout).

If `wsi-stream` itself dies, its keepalives stop and the server closes the microphone
15 s later and finishes the transcription, but nobody is left to paste it. The server
keeps that dictation's journal, stays up (even past its idle timeout) and, at the next
Insert, the text it had not yet pasted is put on the clipboard (Ctrl+V) and a notification that stays names
the journal. The new recording then carries on as usual; its own result replaces the
clipboard when it is pasted, so paste the old text first. If the server stops before
the next Insert (logout, a playbook run), the text is still in the journal until logout:

```bash
jq -r .text "$XDG_RUNTIME_DIR"/wsi-dictation/session-*/journal.jsonl | cat
```

### Stop Grace

After the first stop press, every recorder (batch, and streaming in standard,
pre-buffer and server mode) keeps recording for `stop-grace-seconds` (default 3,
range 0-30), then stops. A second press during the grace does nothing (the icon
flashes a red no-entry sign), Escape discards at once, and 0 turns the grace off. In pre-buffer mode a stop pressed while
the model is still loading closes the microphone on the same schedule; what was
recorded is transcribed once the model has loaded. There is no Settings control yet; set
it with `gsettings` (takes effect on the next recording, no logout):

```bash
gsettings --schemadir ~/.local/share/gnome-shell/extensions/speech-to-text@fedora-desktop/schemas \
    set org.gnome.shell.extensions.speech-to-text stop-grace-seconds 5
```

The recorders read it through `~/.local/bin/_wsi-stop-grace` and refuse to record if
it cannot be read; re-run `play-speech-to-text.yml` to fix that. Why the last words
were lost, per mode: `CLAUDE/Plan/00148-stt-unlimited-dictation-loop-and-buffer/RESEARCH-stop-path.md`.

---

## Usage

### Basic Workflow

1. **Start Recording**: Press **Insert** key

   - 🎤 Red microphone icon appears
   - Desktop notification: "Recording..."
   - The panel shows the elapsed time; each mode stops itself at its limit (batch 30 s,
     see [Recording Limits](#recording-limits))

2. **Speak Clearly**: Say what you want to type

   - Speak at normal pace
   - Minimize background noise
   - Pause briefly between sentences

3. **Stop Recording**: Press **Insert** again

   - The icon turns to the orange "…" at once, so you can see the press was taken, but
     recording carries on for a short grace (3 seconds by default) so the words you
     were still saying are kept; a notification says "Stopping in 3s" (only when
     notifications are on)
   - **Insert** does nothing until the text is pasted; **Escape** still discards at once
   - The icon stays "…" while the text is transcribed
   - Desktop notification: "Transcribing..."

   See [Stop Grace](#stop-grace) to change or turn off the grace.

4. **Text Appears**: Automatically typed at cursor

   - Notification shows preview
   - Press **Enter** sent automatically
   - Text also saved to `~/.cache/speech-to-text/last-transcription.txt`

### Keyboard Shortcuts

| Shortcut        | Action                           | Mode                        |
| --------------- | -------------------------------- | --------------------------- |
| **Insert**      | Start/stop recording             | Default (raw transcription) |
| **Ctrl+Insert** | Record with corporate processing | 🤖 Claude corporate mode    |
| **Alt+Insert**  | Record with natural processing   | 💬 Claude natural mode      |

Ctrl+Insert and Alt+Insert are not bound on a consumer install (see
[Claude Code Post-Processing](#claude-code-post-processing)).

### What Insert Does

There is only ever one recording. Every press does something you can see: a press that
cannot do anything flashes a red no-entry sign, and nothing is queued, so nothing starts
by itself afterwards. Ctrl+Insert and Alt+Insert follow the same rules.

| The icon shows                                                    | Insert                                                                       | Escape                 |
| ----------------------------------------------------------------- | ---------------------------------------------------------------------------- | ---------------------- |
| Ready (default colour, or the green/red of the last one)          | Starts a recording (the purple hourglass shows until the microphone is open) | Nothing                |
| Blue document: ready, and transcribing recordings (`stt`)         | Starts a recording; the recordings pause until it is done                    | Nothing                |
| Purple hourglass: starting, or waiting for the server             | Cancels the start (grey crossed-out microphone until it has stopped)         | Nothing                |
| Orange microphone: preparing (batch and pre-buffer are capturing) | Stops; what was already heard is transcribed                                 | Nothing                |
| Red badge with the time: recording                                | Stops, after the [stop grace](#stop-grace)                                   | Discards the dictation |
| Orange "…": the stop grace (microphone still open)                | Nothing (no-entry flash)                                                     | Discards the dictation |
| Orange "…" transcribing, or orange hourglass: finishing           | Nothing (no-entry flash); press again once the icon is ready                 | Nothing                |
| 🤖 or 💬: Claude is post-processing the transcript                | Nothing (no-entry flash); press again once the icon is ready                 | Nothing                |
| Red record dot: a recording the panel did not start               | Stops it after the grace, once (starts nothing; press again once ready)      | Nothing                |

A recording the panel did not start is one that outlived its panel: GNOME turns
extensions off while the screen is locked, so a dictation still running when you unlock
has lost the panel that started it. The panel looks for one when it starts and at each
press, shows the red record dot instead of the ready icon while it runs, and a press
stops it, with a notification; once its stop has begun, a press does nothing. In server
mode, a press while the server is still
transcribing the previous dictation waits (purple hourglass) and records as soon as the
server is free; a start the server refuses for another reason turns the icon red for two
seconds and the menu shows why (the server's log, `server.log`, names every refusal).

### Extension Menu

Click the extension icon in the top bar to access:

- **Auto-paste at cursor** and **Debug Logging** — quick toggles
- **Lower media volume while recording** (on by default) — music or video that is playing
  drops to a third of its own volume (70% becomes 23.3%) when a recording starts, and gets
  exactly its old volume back when the microphone closes (or on Escape, or if the recorder
  dies). It is the playing app's own volume (its slider under Settings, Sound, Volume
  Levels), never the system volume. A volume you change yourself during the recording is
  left as you set it. A new stream of the same app that the sound server started at the
  lowered volume (the next track) is put back too; if the app's stream ended and none of it
  is left, the panel shows an error, since the app may start its next stream at the lowered
  volume. A player whose sound cannot be found (one that is not using the
  PipeWire pulse server under its own process or name) is paused instead and played again.
  Done by `_wsi-lower-media-volume` over MPRIS and `pactl` (Plan 00212). If that command is
  killed outright, the volume stays low and the panel shows an error.
- **Copy Last Transcription**, **View Debug Log...**, **Create Article...**
- **Post-Process Last Transcription: Corporate** and **: Natural** — run the
  [Claude post-processing](#claude-code-post-processing) of Ctrl+Insert or Alt+Insert on
  the last transcription, after the dictation (see below)
- **Manage Whisper Models...**, **Server Manager...**
- **Settings...** — opens the extension's own Preferences window (language, model,
  streaming mode, Claude Code post-processing)

### Batch Mode (Default)

**Best for**: Most use cases, accurate transcription

```
You: Press Insert → Speak "Hello world, this is a test" → Press Insert
System: [2-3 seconds processing]
Output: Hello world, this is a test.
```

**Characteristics:**

- Fast processing (2-5 seconds typical)
- High accuracy
- Complete sentence transcription
- GPU acceleration (or CPU fallback)

### Streaming Mode (Real-Time)

**Best for**: Long dictation, seeing words as you speak

Enable via the extension menu: **Settings... → Streaming Mode → Streaming mode**

```
You: Press Insert → Start speaking "The quick brown fox..."
System: [Words appear in real-time as you speak]
Output: The quick brown fox jumps over the lazy dog.
```

**Characteristics:**

- Words appear instantly while speaking (standard and pre-buffer mode preview)
- Stops at 120 s; for longer dictation use [Continuous Dictation](#continuous-dictation)
- Higher GPU load
- Experimental feature
- Standard mode pastes the selected model's final transcription. If that does not
  finish, nothing is pasted: the live preview text (lower quality) goes to the clipboard
  and an error notification says so
- Server mode transcribes with the selected model in the warm server (no preview text)

### Claude Code Post-Processing

Enhance transcriptions with AI-powered formatting:

#### Corporate Mode (🤖 Ctrl+Insert)

**Use for**: Emails, documentation, professional communication

```
Raw: "um so basically what I'm trying to say is we need to like schedule a meeting"
Corporate: "We need to schedule a meeting."
```

**What it does:**

- Removes filler words (um, uh, like, you know)
- Fixes grammar and punctuation
- Professional but approachable tone
- Organizes into paragraphs
- Preserves core meaning

#### Natural Mode (💬 Alt+Insert)

**Use for**: Chat messages, personal notes, casual communication

```
Raw: "hey can you um grab some milk at the store"
Natural: "Hey, can you grab some milk at the store?"
```

**What it does:**

- Removes filler words
- Fixes punctuation and capitalization
- Keeps contractions and casual tone
- Preserves informal style

### Command-Line Usage (Advanced)

The backend script can be called directly:

```bash
# Basic usage
wsi

# Debug mode (verbose output)
wsi -d

# Clipboard mode (Ctrl+V to paste)
wsi -c

# Auto-paste without Enter key
wsi -a --no-auto-enter

# Force language
wsi -l en

# Claude processing
wsi --claude-process --claude-model sonnet --claude-style corporate
```

### Transcribing Recordings (`stt`)

`stt` transcribes audio files, such as dictation recorded on a phone and synced through an
rclone mount, into a `<recording>.stt.md` sidecar beside each recording. It uses the warm
streaming server's model, so dictation and file transcription share one model in GPU memory;
the server is started if it is not running. Dictation comes first: while you dictate, the
file job pauses after the window it is on, then carries on. While recordings are being
transcribed, the idle panel icon is a blue document instead of the microphone.

```bash
stt ~/mnt/<drive>/<recordings folder>          # transcribe everything without a sidecar
stt --list ~/mnt/<drive>/<recordings folder>   # done / pending / waiting / short, per recording
stt --short ~/mnt/<drive>/<recordings folder>  # only the accidental taps, a path a line
```

A path is a recording folder (a folder of audio parts plus the phone app's `manifest.json`),
an audio file, or a folder of those. A recording is sent only once its manifest says
`COMPLETE`, or `INTERRUPTED` (stopped early, by a flat battery or a crash), and every part has
synced with its recorded size and MD5. While it says `ACTIVE` it waits (the app uploads the
manifest only once recording has stopped, so this should not happen); any
other state is a failure that names it. An audio file with
no manifest once it has gone a minute unchanged; one shorter than
`--min-seconds` (default 3) is skipped as an accidental recording. The sidecar has YAML front
matter (source, the manifest's `recording_state`, so an `INTERRUPTED` transcript says its end
may be missing, length, language, model, and the audio it was made from: each part's size and
MD5) and the text in paragraphs, each opened by its time. When a recording's audio no longer
matches its sidecar (replaced or re-synced), `stt --list` shows it as `stale` and `stt`
transcribes it again over the old sidecar; a folder is checked against its manifest without
reading the audio.
The language is the panel's setting unless `--language` names one (`auto` detects it).

#### Watching folders (`stt-watch.timer`)

List the folders in `host_vars/localhost.yml` and re-run `play-speech-to-text.yml`; every 5
minutes `stt` then runs over them by itself:

```yaml
stt_watch_folders:
  - "/home/{{ user_login }}/mnt/<drive>/<recordings folder>"
```

Nothing is sent early. A recording with a `manifest.json` waits until the manifest says
`COMPLETE` or `INTERRUPTED` and every part has synced, and a part whose size or MD5 is not the manifest's is a
failure. An audio file with no manifest is sent once it has gone a minute unchanged, so a
file still being copied in is left for a later run. Any folder can be watched. For an rclone
mount, name the folder inside the mount, never the mountpoint (the play refuses one listed in
`rclone_mounts`): a mount that is down then makes the folder missing, and the run fails instead
of finding nothing. The warm server is started only when
something is pending, so a run with nothing new costs no GPU memory. Runs happen only while you
are logged in to the desktop.

A failed run raises a desktop notification that stays, at most once an hour. `stt` stops at the
first failure, so a corrupt recording holds back the ones after it until it is moved aside. Why
it failed: `journalctl --user -u stt-watch.service -n 30 --no-pager`. Removing the list (or
emptying it) and re-running the play stops the timer.

---

## Claude Code Post-Processing

On a consumer install (`./run.bash --consumer`) post-processing is not offered: Ctrl+Insert,
Alt+Insert, the panel's Post-Process items, Create Article and the Claude settings are
hidden, and plain dictation (Insert) works as below.

### How It Works

```
┌──────────────┐      ┌──────────────┐      ┌──────────────┐
│  Whisper     │ -->  │  Claude Code │ -->  │  Final Text  │
│  Raw Output  │      │  AI Polish   │      │  (Enhanced)  │
└──────────────┘      └──────────────┘      └──────────────┘
```

1. Whisper transcribes your speech (raw text)
2. Text logged to `~/.local/share/speech-to-text/debug.log`
3. Claude Code processes text with style-specific prompt
4. Enhanced text replaces raw transcription
5. Result auto-pasted at cursor (no Enter after it), or with auto-paste off put on the
   PRIMARY selection (middle-click)

The style is chosen by the key that **starts** the recording; the key that stops it does
not change it. If Claude fails, nothing is pasted, the raw text is on the clipboard
(Ctrl+V) and a notification that stays says why, even with Show Notifications off.

### Post-Processing After the Fact

Forgot Ctrl+Insert? The menu's **Post-Process Last Transcription: Corporate (as
Ctrl+Insert)** and **: Natural (as Alt+Insert)** run the same post-processing on the last
transcription (the text Copy Last Transcription gives, less any `speech-to-text:"…"`
marker), using the Claude model and token from Settings. A notification says it started;
when Claude answers, its text is on the **clipboard** (Ctrl+V) and a notification shows
the start of it. Nothing is pasted, since a menu click leaves no window to paste into for
sure. The result is also saved to `~/.cache/speech-to-text/last-postprocessed.txt`;
`last-transcription.txt`, and so Copy Last Transcription, keeps the transcription. No
transcription yet, or Claude failing, is a notification saying so. The work is done by
`~/.local/bin/_wsi-postprocess --style corporate|natural [--model M]`, which can be run by
hand too.

### Customizing Prompts

Prompt templates are stored in `~/.config/speech-to-text/`:

```bash
# Corporate style prompt
~/.config/speech-to-text/claude-prompt-corporate.txt

# Natural style prompt
~/.config/speech-to-text/claude-prompt-natural.txt
```

**Customization workflow:**

1. Edit prompt template:

   ```bash
   vim ~/.config/speech-to-text/claude-prompt-corporate.txt
   ```

2. Keep `{TRANSCRIPTION}` placeholder intact:

   ```
   Transform this transcription: {TRANSCRIPTION}

   Your custom instructions here...
   ```

3. Test with Ctrl+Insert or Alt+Insert

**Backup protection**: The playbook automatically backs up your custom prompts to `.bak` files before updating system defaults. Your customizations are preserved across playbook re-runs.

### Claude Model Selection

Configure in the extension's Preferences window, or per-invocation on the command line.
There is no Ansible host variable for this setting:

1. Click the extension icon in the top bar → **Settings...**
2. Under **Claude Code Post-Processing**, set **Claude model** (`sonnet` is the default;
   `opus` and `haiku` are also available)

```bash
# Command-line (temporary)
wsi --claude-process --claude-model opus --claude-style natural
```

**Model trade-offs:**

- **haiku**: Fastest, cheapest, good for simple cleanup
- **sonnet**: Best balance (default)
- **opus**: Most capable, best for complex formatting

### Claude Account (Token)

**Claude token** (`claude-token`) chooses the account post-processing runs as: one of the
named tokens in `~/.claude-tokens/ccy/tokens/`, the same ones `cc` and `ccy` offer
(`ccy --create-token` makes one). The newest unexpired file of that name is used.
**Desktop login** (empty) uses the host's own login, which `cc` parks aside while a
named-token session is open, so post-processing fails then with "Not logged in".

**Use the token with the most allowance left** (`claude-token-auto`, off by default) picks
the token instead, at each post-processing: the one with the most 5-hour and weekly
allowance left, as `ccy --token-usage --json` reports it (one small request per token,
unless read in the last 15 minutes). When no token has any left, post-processing fails,
the notification lists each token and when its limit resets, and the panel shows an amber
warning icon with a menu item saying the same; click the item to clear it, or it clears
itself when a later post-processing finds a token with room. The choice is made by
`~/.local/bin/_wsi-claude-token`; why this measure and not retrying on a limit error is in
Plan 00208's `subagent-reports/261016-stt-token-auto-research.md`.

If post-processing fails for any reason, **nothing is pasted**. The raw transcript goes
on the clipboard (Ctrl+V), the icon turns red, and the panel menu (and a notification,
if notifications are on) says why.

---

## Icon Reference

The extension icon indicates current status:

The panel shows a single microphone icon whose **colour** carries the state (it swaps to
a loading icon while transcribing):

| Appearance                      | Status      | Meaning                                                           |
| ------------------------------- | ----------- | ----------------------------------------------------------------- |
| Default colour                  | Idle        | Ready: Insert starts a recording                                  |
| Blue document                   | Idle, files | Ready; recordings are being transcribed and pause for a dictation |
| Purple hourglass                | Please wait | The press was taken; the recording is starting                    |
| Orange hourglass                | Finishing   | The last dictation is still finishing; Insert does nothing        |
| Red no-entry sign (a moment)    | Blocked     | Insert did nothing: the last dictation is not finished yet        |
| Grey crossed-out microphone     | Cancelling  | Insert cancelled a start; ready once the recorder has stopped     |
| Orange                          | Preparing   | Starting up                                                       |
| Red badge with the elapsed time | Recording   | Listening to your voice (Insert to stop); amber when behind       |
| Red record dot                  | Not ours    | A recording the panel did not start is running (Insert stops it)  |
| Orange, loading icon            | Processing  | Transcribing audio                                                |
| 🤖 or 💬 in place of the icon   | Claude      | Claude is post-processing the transcript (Ctrl+ or Alt+Insert)    |
| Green (2 seconds)               | Success     | Transcription delivered (the only green)                          |
| Red microphone (2 seconds)      | Error       | The panel menu says why; check the debug log                      |

The ready icon is shown only when no recorder the panel started is still running, so a
press on it always starts a recording. In Claude post-processing modes the panel
**label** is additionally prefixed with 🤖 (corporate, Ctrl+Insert) or 💬 (natural,
Alt+Insert), and the same emoji replaces the icon while Claude post-processes.

**Desktop notifications** also show:

- Recording status
- Transcription preview
- Error messages
- Paste instructions

---

## Troubleshooting

### CUDA / GPU Issues

**Symptom**: Slow transcription, "GPU not available" in logs

**Solutions:**

1. Verify NVIDIA drivers installed:

   ```bash
   nvidia-smi
   ```

   Should show GPU info and CUDA version.

2. Check CUDA libraries:

   ```bash
   python3 -c "import nvidia.cublas; import nvidia.cudnn; print('CUDA libs OK')"
   ```

3. Reinstall with fresh CUDA:

   ```bash
   pip uninstall -y nvidia-cublas-cu12 nvidia-cudnn-cu12
   ./playbooks/imports/optional/common/play-speech-to-text.yml
   ```

4. If the GPU is still unavailable, the default `auto` model stops with an error naming the
   broken CUDA setup rather than quietly running on the CPU. To dictate on the CPU until it
   is fixed, pick a model explicitly in Settings (Whisper Model), e.g. `small`.

### ydotool Permission Errors

**Symptom**: "ydotool socket not writable", auto-paste fails

**Solution:**

```bash
# Check socket exists and has correct permissions
ls -l /run/ydotool.socket
# Should show: srw-rw-rw- (0666 permissions)

# Restart service
sudo systemctl restart ydotool

# Verify service is running
systemctl status ydotool --no-pager
```

The playbook configures ydotool as a system service with world-writable socket (`0666`).

### Extension Not Loading

**Symptom**: Extension not visible in top bar

**Solutions:**

1. Check extension is enabled:

   ```bash
   gnome-extensions list --enabled | grep speech-to-text
   ```

2. Manually enable:

   ```bash
   gnome-extensions enable speech-to-text@fedora-desktop
   ```

3. Check GNOME Shell logs:

   ```bash
   journalctl --user -u org.gnome.Shell --since "5 minutes ago" --no-pager | grep -i speech
   ```

4. Re-run playbook:

   ```bash
   ./playbooks/imports/optional/common/play-speech-to-text.yml
   ```

### Keybinding Conflicts

**Symptom**: Insert key doesn't trigger recording

**Solutions:**

1. Check for conflicts:

   ```bash
   # List all keybindings
   gsettings list-recursively | grep -i insert
   ```

2. Test key detection:

   ```bash
   # Install wev (included in playbook)
   wev
   # Press Insert key and verify event fires
   ```

3. Alternative: Use extension menu to start recording

### No Speech Detected

**Symptom**: "No speech detected" error after recording

In server mode the server counts the audio the microphone actually delivered. When that
is under half the recording's length (a recording of at least 2 s), the microphone is
named as the cause instead: with no text, the icon turns red, the menu says how many
seconds of audio arrived, and a notification stays until dismissed, **even with
notifications turned off**. With some text, it is pasted and the same lasting
notification warns that part of the dictation may be missing. A Bluetooth headset that
stops sending sound is the usual cause.

**Possible causes:**

1. **Microphone not working**:

   ```bash
   # Test microphone
   pw-record --rate 44100 test.wav
   # Speak for 5 seconds, then Ctrl+C
   # Play back
   pw-play test.wav
   ```

2. **Wrong input device selected**:

   - Open GNOME Settings → Sound → Input
   - Verify correct microphone is selected
   - Adjust input volume (70-90% recommended)

3. **Background noise too high**:

   - Reduce ambient noise
   - Move closer to microphone
   - Use noise-cancelling microphone if available

4. **Language mismatch**: check **Settings... → Transcription → Language**, or try
   language detection (see [Language Configuration](#language-configuration)).

### Slow Transcription

**Symptom**: Takes >10 seconds to transcribe short phrases

**Solutions:**

1. **Use a smaller model**: in **Settings... → Transcription → Whisper Model**, choose
   `base` or `tiny` instead of `auto` (download it first with **Manage Whisper Models...**).

2. **Check GPU is being used**:

   ```bash
   # During transcription, check GPU activity
   nvidia-smi -l 1
   # Should show ~80-100% GPU utilization
   ```

3. **Reduce model size** if VRAM insufficient:

   ```bash
   # Check VRAM usage
   nvidia-smi
   ```

4. **Close other GPU applications** (browsers with hardware acceleration, games, etc.)

### Incorrect Transcription

**Symptom**: Wrong words, incorrect spelling

**Solutions:**

1. **Speak more clearly**:

   - Normal pace, not too fast
   - Enunciate clearly
   - Pause between sentences

2. **Reduce background noise**

3. **Use a larger model** for better accuracy: in **Settings... → Transcription →
   Whisper Model**, choose `large-v3-turbo`, `large-v3` or, for English,
   `distil-large-v3.5` (on a GPU, `auto` already picks one of these).

4. **Force the correct language**: set **Settings... → Transcription → Language**
   rather than relying on language detection.

5. **Check microphone quality** - some built-in laptop mics are poor quality

### Streaming Mode Issues

**Symptom**: RealtimeSTT not working, dependencies fail to install

**Solutions:**

1. **Manual install** (if playbook fails):

   ```bash
   pip install --user RealtimeSTT portaudio-devel
   ```

2. **System dependencies**:

   ```bash
   sudo dnf install portaudio-devel python3-devel
   ```

3. **Check script exists**:

   ```bash
   ls -l ~/.local/bin/wsi-stream
   chmod +x ~/.local/bin/wsi-stream
   ```

4. **Test streaming mode**:

   ```bash
   wsi-stream --debug
   ```

### Debug Logs

All operations are logged for troubleshooting:

```bash
# View recent logs
tail -n 100 ~/.local/share/speech-to-text/debug.log

# Real-time logging
tail -f ~/.local/share/speech-to-text/debug.log

# Enable verbose logging
wsi -d  # Run with debug flag
```

**Log rotation**: Logs auto-rotate at 1MB to prevent disk space issues.

---

## Architecture

### System Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                     GNOME Shell Extension                       │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │  UI: Icon, Menu, Keybindings (Insert, Ctrl+Insert)      │   │
│  │  DBus: Signals (StateChanged, Error, Progress)          │   │
│  └────────────────┬─────────────────────────────────────────┘   │
└────────────────────┼─────────────────────────────────────────────┘
                     │ Spawns
                     ▼
┌─────────────────────────────────────────────────────────────────┐
│                    WSI Backend Script                           │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │  Audio: pw-record → sox resample → wav file             │   │
│  │  Transcription: faster-whisper (GPU) or whisper.cpp     │   │
│  │  Post-process: _wsi-claude-process (optional)           │   │
│  │  Output: ydotool auto-paste or clipboard                │   │
│  └────────────────┬─────────────────────────────────────────┘   │
└────────────────────┼─────────────────────────────────────────────┘
                     │ Calls
                     ▼
┌─────────────────────────────────────────────────────────────────┐
│               Transcription Engines                             │
│  ┌─────────────────────┐    ┌──────────────────────────────┐   │
│  │  faster-whisper     │    │  RealtimeSTT (streaming)    │   │
│  │  - GPU: CUDA        │    │  - standard, pre-buffer     │   │
│  │  - CPU: fallback    │    │  - Higher GPU load          │   │
│  │  - Batch mode       │    │  - Experimental             │   │
│  │  - Server mode:     │    └──────────────────────────────┘   │
│  │    continuous: VAD  │                                       │
│  │    cuts, ordered    │                                       │
│  │    worker. Off: one │                                       │
│  │    clip, no VAD     │                                       │
│  └─────────────────────┘                                       │
└─────────────────────────────────────────────────────────────────┘
                     │ Optional
                     ▼
┌─────────────────────────────────────────────────────────────────┐
│              Claude Code Post-Processing                        │
│  ┌──────────────────────────────────────────────────────────┐   │
│  │  Input: Raw transcription                                │   │
│  │  Prompt: ~/.config/speech-to-text/claude-prompt-*.txt   │   │
│  │  Model: sonnet (default), opus, haiku                   │   │
│  │  Output: Enhanced, formatted text                        │   │
│  └──────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────┘
```

### File Locations

```
System Files:
  /usr/bin/pw-record         - PipeWire audio capture
  /usr/bin/sox               - Audio resampling
  /usr/bin/ydotool           - Keyboard simulation
  /run/ydotool.socket        - ydotool daemon socket (0666)

Extension:
  ~/.local/share/gnome-shell/extensions/speech-to-text@fedora-desktop/
    ├── extension.js         - Main extension logic
    ├── metadata.json        - Extension metadata
    └── schemas/             - GSettings schema

Scripts:
  ~/.local/bin/
    ├── wsi                  - Main backend (batch mode)
    ├── wsi-stream           - Streaming mode backend
    ├── _wsi-stream-server   - Warm server for streaming Server mode and stt
    ├── stt                  - Recordings into .stt.md sidecars (warm server's model)
    ├── _wsi-setting         - Prints one of the extension's settings
    ├── _wsi-stop-grace      - Prints the stop grace (stop-grace-seconds)
    ├── _wsi-resolve-model   - Prints the model a recording loads (what auto means)
    ├── _wsi-claude-process  - Claude Code integration
    └── faster-whisper-transcribe - GPU Whisper wrapper

Units:
  ~/.config/systemd/user/wsi-stream-server-at-login.service - Server at login (if set)

Configuration:
  ~/.config/speech-to-text/
    ├── claude-prompt-corporate.txt  - Corporate style prompt
    └── claude-prompt-natural.txt    - Natural style prompt

Data:
  ~/.cache/huggingface/hub/  - Whisper models cache (~41MB-~3GB per model)
  ~/.cache/speech-to-text/   - Last transcription cache
  ~/.local/share/speech-to-text/
    └── debug.log            - Debug logs (auto-rotates at 1MB)
  /dev/shm/                  - Temporary audio files (RAM disk)
```

### Dependencies

**System packages** (via DNF):

- sox - Audio resampling
- ydotool - Keyboard simulation
- wl-clipboard - Wayland clipboard
- zenity - Dialogs
- wev - Wayland event viewer (debugging)
- portaudio-devel - Audio I/O (for RealtimeSTT)
- python3-devel - Python headers

**Python packages** (via pip):

- faster-whisper - GPU-accelerated Whisper
- nvidia-cublas-cu12 - CUDA BLAS library
- nvidia-cudnn-cu12 - CUDA DNN library
- RealtimeSTT - Real-time streaming transcription

---

## Performance Tips

1. **Model selection**: Start with `small`, upgrade to `medium` if accuracy matters more than speed

2. **GPU memory**: Close unnecessary applications before transcribing long sessions

3. **Audio quality**: Better microphone = better accuracy (garbage in, garbage out)

4. **Background noise**: Quiet environment dramatically improves accuracy

5. **Speaking style**: Natural pace, clear enunciation, pauses between thoughts

6. **Claude processing**: Use only when needed - adds 2-5 seconds processing time

---

## Credits

- **Whisper model**: OpenAI
- **faster-whisper**: https://github.com/guillaumekln/faster-whisper
- **RealtimeSTT**: https://github.com/KoljaB/RealtimeSTT
- **Integration**: fedora-desktop project

---

**See also:**

- [NVIDIA Driver Installation](../playbooks.md#play-nvidiayml)
- [Claude Code Setup](../playbooks.md#play-claude-yoloyml)
- [Containerization Guide](../containerization.md)
