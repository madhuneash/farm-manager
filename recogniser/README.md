# Photo recogniser

Small models that look at the photos sent with a question to **Ask for help** and say which disease or pest they
may show. They run on your own computer, only while a question is being answered, and pass their opinion to the AI
helper, which looks up the causes and remedies. The helper is told how sure they are and what they can't do.

They are a hint, not a diagnosis. For cattle and poultry, when either the recogniser or the AI's own look finds a
contagious disease, the answer always starts with keeping the animal apart until a vet has checked it. Neither can
clear what the other saw.

## How it works

[DINOv2](https://github.com/facebookresearch/dinov2) (Meta, Apache 2.0) turns each photo into 1,536 numbers. For each
animal or crop, a small classifier in `models/` (logistic regression) turns those numbers into chances. Each one also
knows "healthy" and "other": not a photo of the sort it knows.

## How well it does

Every figure is for photos the model was not trained on, with near-copies kept on the same side of the split. The
last two columns matter most: the model was tested on a whole photo set, from other people and places, that it had
never seen. "Sure" means 70% or more.

| Model | Right | Right when sure | New place: right | New place: right when sure | Used as |
|---|---|---|---|---|---|
| Black gram | 97% | 100% | 75–80% | 94% | strong hint |
| Sugarcane | 92% | 99% | 59–74% | 87–93% | strong hint |
| Cattle and buffalo (photos of cattle) | missed 8% of the sick, flagged 5% of the healthy | | 69–73% | 76–79% | unsure |
| Chickens (**droppings only**) | 94% | 97% | 71–77% | 84–95% | unsure |
| Banana | 94% | 98% | 22–98% | 8–100% | unsure |
| Chilli | 90% | 98% | healthy leaves only: 53–99% | 55–100% | unsure |
| Groundnut | 85% | 96% | 44–72% | 50–98% | unsure |
| Coconut | 97% | 99% | no second set | | unsure |
| Brinjal | 78% | 94% | no comparable second set | | unsure |

A model that isn't right at least 85% of the time when sure in a new place, or couldn't be tested there, never reports
more than 60%, so the helper lists its answer as a possibility and says how to check.

Tried and left out: **rice** (20–30% right in a new place) and **varroa mites on bees** (69% right, and trained on
close-ups from a special camera).

Known weak spots: in the coconut photos each disease shows a different part of the palm, so a healthy trunk could be
taken for stem bleeding. The healthy palms are ordinary photos nobody checked for disease.

## Setting it up

From the project folder, with [uv](https://docs.astral.sh/uv/) installed (about 1.1 GB):

```
uv venv --python 3.12 data/recogniser/venv
uv pip install --python data/recogniser/venv -r recogniser/requirements.txt
```

Download `config.json` and `model.safetensors` from [facebook/dinov2-base](https://huggingface.co/facebook/dinov2-base)
into `data/recogniser/dinov2-base/`. Then set `FARM_RECOGNISER_PYTHON` to the full path of the venv's Python and
restart Farm Manager; its log says "photo recogniser enabled". A paired phone uses the laptop's.

## Cutting out products

`cutout.py` finds the outline of a product so its background can be made white. It is optional and runs on this computer only.

1. Set up the Python environment as above. Its `onnxruntime` (17 MB, MIT licence) runs the model.
2. Download `onnx/model.onnx` (224 MB, MIT licence) from `onnx-community/BiRefNet_lite-ONNX` on Hugging Face and save it as
   `data/recogniser/cutout/model.onnx`.
3. Restart Farm Manager. **Plain white background** then cuts the product out.

It takes about 12 seconds a photo and briefly needs **6.7 GB of memory**. If that much isn't free, the page asks you to close some programs.
In a photo of a heap, pieces at the edges may be left out, so look at the result before you use it.

**With a cloud AI instead:** on the phone, open Settings, Assistant, **Key for cutting out photos**. On the laptop it is under Website shop, Sell
elsewhere, Your accounts. The key is tried first, which is free, and then kept encrypted on the laptop. `FARM_PICTURE_PROVIDER` and
`FARM_PICTURE_KEY` in the settings file also work; a key saved in the app goes before them. The key is used only when you
press **Cut it out with ... (paid)**. Gemini needs billing turned on, and OpenAI may ask you to verify your organization first.

Without either, only a background that is already plain can be whitened.

## Photo credits

The models were trained on these openly licensed photo sets. The photos themselves are not in this repository. Labels
were grouped and renamed, and some photos were left out.

| For | Photo sets |
|---|---|
| Cattle | [Mendeley ggpwpscjvm](https://data.mendeley.com/datasets/ggpwpscjvm/1), [Zenodo 7779246](https://zenodo.org/records/7779246), [Zenodo 11003967](https://zenodo.org/records/11003967) (Francesco Branda) |
| Chickens | [Zenodo 4628934](https://zenodo.org/records/4628934), [Zenodo 5801834](https://zenodo.org/records/5801834); birds from [iNaturalist](https://www.inaturalist.org) |
| Coconut | [Mendeley gh56wbsnj5](https://data.mendeley.com/datasets/gh56wbsnj5/1); palms from [iNaturalist](https://www.inaturalist.org) |
| Black gram | [zfcv9fmrgv](https://doi.org/10.17632/zfcv9fmrgv.3), [z55yrbmn2d](https://doi.org/10.17632/z55yrbmn2d.3) |
| Sugarcane | [9424skmnrk](https://doi.org/10.17632/9424skmnrk.1), [sugarcane plant diseases](https://www.kaggle.com/datasets/akilesh253/sugarcane-plant-diseases-dataset) (CDLA-Sharing 1.0), [sugarcane_disease_classification](https://huggingface.co/datasets/InriaXagriscienceFM/sugarcane_disease_classification) |
| Banana | [9tb7k297ff](https://doi.org/10.17632/9tb7k297ff.1), [rjykr62kdh](https://doi.org/10.17632/rjykr62kdh.1), [5nfjzntwd8](https://doi.org/10.17632/5nfjzntwd8.3) |
| Chilli | [tf9dtfz9m6](https://doi.org/10.17632/tf9dtfz9m6.2), [Figshare 32820110](https://doi.org/10.6084/M9.FIGSHARE.32820110) |
| Groundnut | [x6x5jkk873](https://doi.org/10.17632/x6x5jkk873.2), [22p2vcbxfk](https://doi.org/10.17632/22p2vcbxfk.3) |
| Brinjal | [6yg6vktrc2](https://doi.org/10.17632/6yg6vktrc2.1), [ngc58fsxgd](https://doi.org/10.17632/ngc58fsxgd.1) |

All are CC BY 4.0 unless noted; the iNaturalist photos are CC0 or CC BY, by their observers. Many were read from the
copies kept by [Project AgML](https://project-agml.github.io/) and InriaXagriscienceFM on Hugging Face.
