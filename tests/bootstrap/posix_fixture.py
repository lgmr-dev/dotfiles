import os
from pathlib import Path
import shutil


def bash():
    if os.name == "nt":
        git = shutil.which("git")
        if git:
            git_bash = Path(git).resolve().parents[1] / "bin/bash.exe"
            if git_bash.is_file():
                return str(git_bash)
        raise RuntimeError("POSIX boundary fixtures on Windows require Git Bash")
    found = shutil.which("bash")
    if not found:
        raise RuntimeError("POSIX boundary fixtures require Bash")
    return found


def shell_path(path):
    path = Path(path).resolve()
    if os.name == "nt":
        if len(path.drive) != 2 or path.drive[1] != ":":
            raise ValueError("Git Bash fixtures require a local drive path")
        return "/" + path.drive[0].lower() + path.as_posix()[2:]
    return str(path)
