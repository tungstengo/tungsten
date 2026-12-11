## Benchmark: 5000 companies, 4 CPUs, go1.27.5, PHP 8.5.13

### In the browser (median ms, 90th percentile in brackets)

|  | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| Open list (warm cache) | 143 (154) | 278 (336) | 171 (189) |
| Search "Oak Dental" | 312 (322) | 687 (702) | 689 (706) |
| Sort by name | 46 (57) | 176 (186) | 161 (166) |
| Open edit form | 44 (48) | 231 (268) | 195 (213) |
| First visit, empty cache | 57 ms, 282 KB | 201 ms, 423 KB | 177 ms, 368 KB |

### Under load: pages per second (saves per second)

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 257/s (0/s) | 14/s (0/s) | 18/s (0/s) |
| 10 | 674/s (0/s) | 40/s (0/s) | 51/s (0/s) |
| 50 | 710/s (0/s) | 40/s (0/s) | 52/s (0/s) |
| 100 | 713/s (0/s) | 41/s (0/s) | 56/s (0/s) |

### Under load: open the list, median / 99th percentile ms

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 4 / 5 | 85 / 93 | 70 / 79 |
| 10 | 14 / 23 | 300 / 398 | 215 / 293 |
| 50 | 58 / 105 | 1265 / 1605 | 983 / 1254 |
| 100 | 113 / 227 | 2415 / 3078 | 1726 / 2369 |

### Under load: open a form, median / 99th percentile ms

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 4 / 5 | 53 / 63 | 40 / 47 |
| 10 | 15 / 26 | 204 / 285 | 171 / 238 |
| 50 | 79 / 133 | 1182 / 1485 | 946 / 1209 |
| 100 | 157 / 283 | 2383 / 2974 | 1747 / 2413 |

### Under load: save a form, median / 99th percentile ms

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | – | – | – |
| 10 | – | – | – |
| 50 | – | – | – |
| 100 | – | – | – |

### Memory after the load (Pss: memory shared between processes counted once)

|  | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| Server processes | 80 MB | 218 MB | 375 MB |
