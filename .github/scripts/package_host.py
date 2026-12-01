"""Package the Windows Host built and smoke-tested by verify.yml."""

from pathlib import Path
import hashlib
import json
import os
import subprocess
import zipfile

ROOT = Path(__file__).resolve().parents[2]
OUTPUT = ROOT / "build/verified-host"
OUTPUT.mkdir(parents=True, exist_ok=True)
executable = ROOT / "x64/Release/cs2-external-esp.exe"
help_result = subprocess.run([str(executable), "--help"], capture_output=True, text=True, check=True, timeout=20)
if "--probe-game" not in help_result.stdout:
    raise RuntimeError("Host help smoke test failed")
probe = subprocess.run([str(executable), "--probe-game"], capture_output=True, text=True, timeout=20)
if probe.returncode != 2 or "CS2 process not found" not in probe.stdout:
    raise RuntimeError("Host missing-game diagnostic failed")
headless = subprocess.run([str(executable), "--headless"], capture_output=True, text=True, timeout=20)
if headless.returncode != 2 or "requires --mode=host" not in headless.stderr:
    raise RuntimeError("Host headless-mode validation failed")
package = OUTPUT / "release.zip"
with zipfile.ZipFile(package, "w", zipfile.ZIP_DEFLATED) as archive:
    archive.write(executable, "cs2-external-esp.exe")
    archive.write(executable.with_suffix(".pdb"), "cs2-external-esp.pdb")
    archive.write(ROOT / "README.md", "README.md")
    archive.write(ROOT / "LICENSE", "LICENSE")
    archive.write(ROOT / "assets/themes/themes.sl", "scripts/themes.sl")
with zipfile.ZipFile(package) as archive:
    if archive.testzip() is not None:
        raise RuntimeError("Host ZIP verification failed")
report = {
    "commit": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
    "run_id": os.environ.get("GITHUB_RUN_ID"),
    "tests": ["Windows process-memory regression test", "MSBuild Release x64", "Host --help", "Host --probe-game without CS2", "Headless mode argument validation"],
    "remaining_validation": ["Tencent YYB Wine game data and overlay runtime"],
    "sha256": {package.name: hashlib.sha256(package.read_bytes()).hexdigest()},
}
(OUTPUT / "verification-host-Windows.json").write_text(json.dumps(report, indent=2) + "\n")
(OUTPUT / "SHA256SUMS-host-Windows.txt").write_text(f"{report['sha256'][package.name]}  {package.name}\n")
