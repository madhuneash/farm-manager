-- Where to look in a photo: a box around the animal's head, as fractions of the picture's width and height,
-- JSON {"x":0.3,"y":0.1,"w":0.4,"h":0.4}. Empty until someone frames it. The slideshow shows only this part,
-- so a background of animals reads as faces rather than odd slices of whole bodies.
ALTER TABLE photos ADD COLUMN focus TEXT NOT NULL DEFAULT '';
