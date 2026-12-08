# Windows Terminal

`settings.fragment.jsonc` holds the fields that setup owns. Setup merges them
into the settings of the unpackaged stable Terminal, in the Local AppData folder
that Windows reports. By default, that file is:

```text
%LOCALAPPDATA%\Microsoft\Windows Terminal\settings.json
```

Setup does not replace the file. Other settings, profiles, comments and line
endings stay. Store, Preview and Canary installations keep their own settings.

Setup keeps a `defaultProfile` that is not empty, even when it is Windows
PowerShell. When it is absent or empty, the managed PowerShell profile becomes
the default.

Windows Terminal needs Windows 10 build 19041 or later.
