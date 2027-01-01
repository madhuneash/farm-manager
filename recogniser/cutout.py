"""Finds the outline of the product in a photo, so that its background can be taken away.

Farm Manager starts it for one photo and it ends with the answer:
    python cutout.py <model.onnx>      stdin: the photo      stdout: a grey PNG of the same shape, white = product
The model is BiRefNet (MIT licence, github.com/ZhengPeng7/BiRefNet). Nothing leaves this computer.
"""
import io
import os
import sys

import numpy as np
import onnxruntime as ort
from PIL import Image, ImageOps

SIDE = 1024


def main():
    photo = ImageOps.exif_transpose(Image.open(io.BytesIO(sys.stdin.buffer.read()))).convert("RGB")
    x = np.asarray(photo.resize((SIDE, SIDE), Image.Resampling.BILINEAR), np.float32) / 255
    x = ((x - np.float32([0.485, 0.456, 0.406])) / np.float32([0.229, 0.224, 0.225])).transpose(2, 0, 1)[None]
    opt = ort.SessionOptions()
    opt.intra_op_num_threads = max(1, (os.cpu_count() or 2) // 2)  # the computer stays usable
    opt.log_severity_level = 4
    opt.enable_cpu_mem_arena = opt.enable_mem_pattern = False  # slower, but holds on to less memory
    net = ort.InferenceSession(sys.argv[1], opt, providers=["CPUExecutionProvider"])
    want = net.get_inputs()[0]
    y = net.run(None, {want.name: x.astype(np.float16) if "16" in want.type else x})[-1].astype(np.float32).squeeze()
    if y.min() < 0 or y.max() > 1:
        y = 1 / (1 + np.exp(-np.clip(y, -30, 30)))
    mask = Image.fromarray((y * 255).astype(np.uint8)).resize(photo.size, Image.Resampling.BILINEAR)
    mask.save(sys.stdout.buffer, "PNG")


if __name__ == "__main__":
    try:
        main()
    except Exception as e:
        if isinstance(e, MemoryError) or "alloc" in str(e).lower():
            sys.exit("NO MEMORY")
        raise
