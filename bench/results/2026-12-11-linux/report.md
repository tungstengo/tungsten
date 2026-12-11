## Benchmark: 5000 companies, 4 CPUs, go1.27.5, PHP 8.5.13

### In the browser (median ms, 90th percentile in brackets)

|  | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| Open list (warm cache) | 143 (154) | 278 (336) | 171 (189) |
| Search "Oak Dental" | 312 (322) | 687 (702) | 689 (706) |
| Sort by name | 46 (57) | 176 (186) | 161 (166) |
| Open edit form | 44 (48) | 231 (268) | 195 (213) |
| First visit, empty cache | 57 ms, 282 KB | 201 ms, 423 KB | 177 ms, 368 KB |

### Under load (pages served per second; list and edit page median / p99 ms)

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| 1 | 257/s · 4 / 5 · 4 / 5 | 14/s · 85 / 93 · 53 / 63 | 18/s · 70 / 79 · 40 / 47 |
| 10 | 674/s · 14 / 23 · 15 / 26 | 40/s · 300 / 398 · 204 / 285 | 51/s · 215 / 293 · 171 / 238 |
| 50 | 710/s · 58 / 105 · 79 / 133 | 40/s · 1265 / 1605 · 1182 / 1485 | 52/s · 983 / 1254 · 946 / 1209 |
| 100 | 713/s · 113 / 227 · 157 / 283 | 41/s · 2415 / 3078 · 2383 / 2974 | 56/s · 1726 / 2369 · 1747 / 2413 |

### Memory after the load (Pss: memory shared between processes counted once)

|  | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| Server processes | 80 MB | 218 MB | 375 MB |
