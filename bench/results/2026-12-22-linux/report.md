## Benchmark: 5000 companies, 4 CPUs, go1.27.5, PHP 8.5.14, Filament v5.12.7

AMD EPYC 7763 64-Core Processor, commit 380962c

### In the browser (median ms, 90th percentile in brackets)

|  | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| Open list (warm cache) | 228 (258) | 242 (360) | 214 (227) |
| Search "Oak Dental" | 371 (399) | 773 (807) | 773 (788) |
| Sort by name | 120 (141) | 255 (273) | 235 (250) |
| Open edit form | 93 (106) | 291 (331) | 287 (319) |
| First visit, empty cache | 125 ms, 347 KB | 234 ms, 454 KB | 254 ms, 397 KB |

### Requests to the server, static files left out

|  | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| Open list | 5 | 1 | 1 |
| Open edit form | 4 | 1 | 1 |
| Save the form | 5 | 2 | 2 |

### Under load: pages per second (saves per second)

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 117/s (13/s) | 10/s (1/s) | 14/s (2/s) |
| 10 | 223/s (25/s) | 27/s (3/s) | 38/s (4/s) |
| 50 | 235/s (25/s) | 32/s (3/s) | 40/s (3/s) |
| 100 | 234/s (25/s) | 38/s (3/s) | 45/s (5/s) |

### Under load: open the list, median / 99th percentile ms

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 9 / 16 | 108 / 118 | 84 / 94 |
| 10 | 47 / 74 | 412 / 600 | 280 / 371 |
| 50 | 211 / 347 | 1724 / 2190 | 1299 / 1728 |
| 100 | 413 / 757 | 3323 / 4248 | 2317 / 3078 |

### Under load: open a form, median / 99th percentile ms

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 7 / 10 | 75 / 95 | 53 / 64 |
| 10 | 36 / 61 | 317 / 458 | 229 / 323 |
| 50 | 163 / 287 | 1685 / 2080 | 1326 / 1682 |
| 100 | 314 / 584 | 3367 / 4156 | 2405 / 3036 |

### Under load: save a form, median / 99th percentile ms

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 11 / 16 | 131 / 169 | 82 / 103 |
| 10 | 65 / 102 | 539 / 764 | 394 / 519 |
| 50 | 393 / 644 | 2793 / 3242 | 1861 / 2441 |
| 100 | 916 / 1432 | 3004 / 3514 | 3760 / 4502 |

### Memory after the load (Pss: memory shared between processes counted once)

|  | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| Server processes | 90 MB | 220 MB | 378 MB |
