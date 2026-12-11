## Benchmark: 5000 companies, 4 CPUs, go1.27.5, PHP 8.5.13

### In the browser (median ms, 90th percentile in brackets)

|  | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| Open list (warm cache) | 148 (165) | 225 (342) | 159 (264) |
| Search "Oak Dental" | 315 (325) | 704 (714) | 704 (715) |
| Sort by name | 53 (66) | 187 (201) | 169 (190) |
| Open edit form | 54 (76) | 214 (246) | 199 (214) |
| First visit, empty cache | 78 ms, 282 KB | 217 ms, 423 KB | 191 ms, 368 KB |

### Under load: pages per second (saves per second)

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 185/s (21/s) | 15/s (2/s) | 18/s (2/s) |
| 10 | 554/s (61/s) | 40/s (4/s) | 48/s (5/s) |
| 50 | 581/s (64/s) | 45/s (5/s) | 52/s (5/s) |
| 100 | 587/s (64/s) | 45/s (5/s) | 57/s (5/s) |

### Under load: open the list, median / 99th percentile ms

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 5 / 10 | 83 / 91 | 70 / 81 |
| 10 | 18 / 33 | 309 / 416 | 234 / 303 |
| 50 | 79 / 144 | 1338 / 1687 | 1033 / 1389 |
| 100 | 154 / 305 | 2553 / 3272 | 1888 / 2534 |

### Under load: open a form, median / 99th percentile ms

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 5 / 7 | 49 / 59 | 39 / 48 |
| 10 | 17 / 30 | 208 / 299 | 186 / 251 |
| 50 | 89 / 148 | 1262 / 1559 | 1006 / 1347 |
| 100 | 174 / 318 | 2543 / 3151 | 1863 / 2486 |

### Under load: save a form, median / 99th percentile ms

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 4 / 22 | 63 / 131 | 46 / 60 |
| 10 | 16 / 32 | 251 / 350 | 198 / 283 |
| 50 | 90 / 155 | 1116 / 1185 | 819 / 890 |
| 100 | 182 / 331 | 2246 / 2342 | 1554 / 1646 |

### Memory after the load (Pss: memory shared between processes counted once)

|  | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| Server processes | 74 MB | 223 MB | 370 MB |
