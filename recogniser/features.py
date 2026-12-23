"""Turns a photo into numbers with DINOv2 (Meta, Apache 2.0). Nothing leaves this computer."""
import numpy as np
import torch
from PIL import Image, ImageOps

SIZE = 336  # the whole photo, squeezed to a square, so that no sore or spot is cropped away
MEAN = np.array([0.485, 0.456, 0.406], np.float32)
STD = np.array([0.229, 0.224, 0.225], np.float32)
Image.MAX_IMAGE_PIXELS = 100_000_000


def load(folder):
    from transformers import AutoModel

    return AutoModel.from_pretrained(folder, local_files_only=True, use_safetensors=True).eval()


def pixels(image):
    if image.format == "JPEG":
        image.draft("RGB", (SIZE * 2, SIZE * 2))  # read big photos at a smaller size: much quicker
    image = ImageOps.exif_transpose(image).convert("RGB").resize((SIZE, SIZE), Image.BICUBIC)
    return ((np.asarray(image, np.float32) / 255 - MEAN) / STD).transpose(2, 0, 1)


def features(model, batch):
    """One row per photo: the picture as a whole, then the average of its parts, scaled to length 1."""
    with torch.inference_mode():
        out = model(torch.tensor(np.stack(batch))).last_hidden_state
    rows = torch.cat([out[:, 0], out[:, 1:].mean(1)], 1).numpy()
    return rows / np.linalg.norm(rows, axis=1, keepdims=True)
