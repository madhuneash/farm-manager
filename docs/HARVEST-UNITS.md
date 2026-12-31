# How harvests are counted

Each crop's harvest is logged in the unit farmers use for it. The app turns that into kg, using about what one weighs, so that the
shop's stock, yields and totals still add up. Weigh a few of yours and correct the weight: the app then offers yours next time.

## Where the units come from

1. **Your last harvest** of that crop in that plot: its unit and weight come first.
2. **The built-in list** (`internal/catalog/harvest.go`).
3. **The AI agent**, which looks up each crop once after you add it. For a crop that isn't in the built-in list its units come first. Its
   weights are marked, so you check them.
4. **The kind of plant**, for a crop nobody has looked up yet: tonnes for timber, quintals for grain, kg for most others.

"Other" is always there for a unit of your own, such as baskets. Without a weight, a harvest is kept as counted but isn't added to kg totals or
the shop's stock.

## Weights backed by a source

| Crop | Unit | About | Source |
|---|---|---|---|
| Coconut | nut | 600 g | TNAU market notes: 550 to 600 g at farm level in Pollachi |
| Banana | bunch | 15 kg | TNAU and NHB: 12 to 30 kg, by variety |
| Papaya | fruit | 2 kg | TNAU varieties: 1.5 to 2.5 kg |
| Moringa | pod | 150 g | KVK field demonstration of PKM 1 |
| Paddy | bag | 75 kg | Tamil Nadu regulated markets (the state's buying centres use 40 kg) |
| Timber | tonne, cubic foot | no weight for a cubic foot | TNAU gives pulpwood yields in tonnes; teak is traded by the cubic foot |
| Betel leaf | leaf | none | TNAU gives yields in leaves |
| Cut flowers | stem | none | Yields are given in stems or spikes |

Jackfruit vary most: the list says 8 kg, while TNAU's improved varieties average 12 kg. The other weights, such as a sugar cane, a pineapple,
a bunch of greens or a crate, are ordinary estimates without a source of their own.
