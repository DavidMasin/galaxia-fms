"""Downloads the three models into models/ and checks that they are the ones this was tested with."""

import hashlib
import io
import pathlib
import shutil
import urllib.request
import zipfile

MODELS = pathlib.Path(__file__).parent / "models"
MMPOSE = "https://download.openmmlab.com/mmpose/v1/projects/rtmposev1/onnx_sdk/"
# (what it becomes, where it is, SHA-256 of the zip). All three have the Apache 2.0 licence.
WANTED = [
    ("people.onnx", MMPOSE + "yolox_tiny_8xb8-300e_humanart-6f3252f9.zip",
     "36e09ca555916253fa1b5d51bec01e48e98e1f0af966c51ce3e844d8c8fc4cfc"),
    ("body.onnx", MMPOSE + "rtmpose-m_simcc-body7_pt-body7-halpe26_700e-256x192-4d3e73dd_20230605.zip",
     "55b81170e236040b59fc792ad0a8315301ac4c079a3bdb1095d838aad3088d18"),
    ("speech", "https://alphacephei.com/vosk/models/vosk-model-small-en-us-0.15.zip",
     "30f26242c4eb449f948e42cb302dd7a686cb29a3423a8367f99ff41780942498"),
]


def install(name, address, checksum):
    if (MODELS / name).exists():
        print(f"{name} is there already.")
        return
    print(f"Downloading {name} ...", flush=True)
    with urllib.request.urlopen(address, timeout=60) as answer:
        data = answer.read()
    if hashlib.sha256(data).hexdigest() != checksum:
        raise SystemExit(f"{address} is not the file that this was tested with. Nothing was installed from it.")
    new = MODELS / (name + ".new")  # Renamed when it is whole, so that a stopped download leaves nothing half done.
    if new.is_dir():
        shutil.rmtree(new)
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        if name.endswith(".onnx"):
            inside = next(item for item in archive.namelist() if item.endswith("end2end.onnx"))
            new.write_bytes(archive.read(inside))
        else:
            for item in archive.infolist():
                path = pathlib.PurePosixPath(item.filename)
                if item.is_dir() or len(path.parts) < 2:
                    continue
                target = new.joinpath(*path.parts[1:])  # Without the zip's own top folder.
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes(archive.read(item))
    new.rename(MODELS / name)


if __name__ == "__main__":
    MODELS.mkdir(exist_ok=True)
    for model in WANTED:
        install(*model)
    print("Everything is there.")
