# Power telemetry

Lavender reads the host's Linux hardware interfaces using the existing read-only sysfs mount. The same Go binary runs on phones, SBCs, mini PCs and desktop servers. Hardware support depends on the kernel, the board wiring and permissions exposed by the host.

## Architecture

Every provider implements the same `Provider.Read(context.Context, sysRoot) []Reading` interface. The collector normalizes values to volts, amps and watts, with optional battery percentage and online status. Each reading has an identity, measurement kind and source. Missing or inaccessible attributes are represented by absent values in JSON and a dash in the UI.

| Module | Responsibility |
| --- | --- |
| [power_supply.go](power_supply.go) | Standard battery, charger and external supply attributes |
| [qualcomm_rradc.go](qualcomm_rradc.go) | Qualcomm PM660 and PMI8998 USB input ADC fallback |
| [powercap.go](powercap.go) | Energy-counter deltas for Intel and AMD power domains |
| [hwmon.go](hwmon.go) | Hardware power monitors, including INA2xx sensors |
| [nut.go](nut.go) | Optional read-only Network UPS Tools client |
| [collector.go](collector.go) | Provider composition, deduplication and power-flow summaries |
| [../gpu](../gpu) | Graphics identity and driver-provided metrics |

The standard Linux interfaces take priority. A device-specific provider should be added only when a documented hardware or driver behavior requires additional decoding. Providers detect driver identity and exported attributes at runtime, so additional phones sharing a PMIC can reuse the same provider. A new provider should include its units, power direction, source and relevant fixture tests.

## Power flow and measurement scope

- **Input power** is measured DC input from a single identifiable online supply.
- **Battery charging and discharge** are derived from the signed battery measurement. Charging is positive and discharge negative in the sensor data.
- **System power estimate** is external DC input minus net battery charging power. On battery-only operation, known discharge power provides an estimate. This includes conversion losses. Ambiguous input paths and incomplete battery measurements leave the estimate unavailable.
- **CPU package power** is calculated from energy counters over elapsed time. Nested core, graphics, DRAM and platform domains may overlap the package. The collector reports each domain separately and avoids counting duplicate package names from MSR/MMIO interfaces twice.
- **Hardware sensor power** describes the rail measured by that sensor. Its physical connection determines the scope.
- **UPS output power** describes the connected UPS load and may include several systems. Real power in watts is used when reported. AC voltage multiplied by current gives apparent power in VA.

A laptop or phone's DC input is after the power adapter. A desktop CPU's package power covers the processor package. Measuring consumption at the wall requires a suitable external meter or UPS.

## Linux power supply class

The kernel exposes supplies in `/sys/class/power_supply`. Voltage, current and power are normally microvolts, microamps and microwatts. The collector reads actual `*_now` attributes, prefers reported power when available, and computes DC power from voltage and current otherwise. Charge limits such as `current_max` and `input_current_limit` are configuration limits.

Charging status normalizes the battery sign when the direction is known. With Full or Unknown status, the signed current is preserved as reported by the kernel. Device-scoped peripheral batteries and supplies are displayed as sensors and excluded from host power estimates.

Reference [Linux power supply class](https://docs.kernel.org/power/power_supply_class.html).

## Qualcomm PM660 and PMI8998

On the Xiaomi Redmi Note 7 (lavender) running Nura with the SDM660 kernel, the PM660 charger reports zero voltage and current when the battery is full, while USB input continues feeding the phone. The Qualcomm SMB charger driver returns zero for these attributes outside the Charging state.

The RRADC driver provides separate channels for actual USB input voltage and current. The provider discovers the IIO device by its `name` (`pm660-rradc` or `pmi8998-rradc`) and finds `usbin_v` and `usbin_i` by their channel labels. It converts raw readings with the corresponding scale and optional offset, using the micro-unit convention of this driver. The fallback replaces the input reading only when standard power telemetry is unavailable and the matching charger reports online. The collector remains independent of device and channel numbering.

Example observed on a fully charged Redmi Note 7:

| Measurement | Value |
| --- | --- |
| USB voltage | 5.156 V |
| USB current | 0.120 A |
| USB power | 0.617 W |
| Battery voltage | 4.211 V |
| Battery current | −0.005859 A |
| Estimated system power | 0.642 W |

These measurements vary with load, cable and charger. They are samples from the actual device.

The same PMI8998 fallback is applicable to Pixel 3 / 3 XL (blueline / crosshatch, Snapdragon 845) where the kernel exposes the matching charger and RRADC channels. Other PM660 boards, including Xiaomi Mi A2 (jasmine) and Redmi Note 5 (whyred), share the PMIC. Only lavender has been tested on physical hardware.

References:

- [Qualcomm SMB charger driver](https://github.com/torvalds/linux/blob/master/drivers/power/supply/qcom_smbx.c)
- [Qualcomm RRADC driver](https://github.com/torvalds/linux/blob/master/drivers/iio/adc/qcom-spmi-rradc.c)
- [PMI8998 device tree](https://github.com/torvalds/linux/blob/master/arch/arm64/boot/dts/qcom/pmi8998.dtsi)
- [Pixel 3 device tree](https://github.com/torvalds/linux/blob/master/arch/arm64/boot/dts/qcom/sdm845-google-common.dtsi)
- [Nura Pixel 3 device package](https://pkgs.nura.eco/package/v25.06/postmarketos/aarch64/device-google-blueline)

### Newer Qualcomm phones

PMIC GLINK battery-manager devices, including Snapdragon 778G+ / SM7325 (Nothing Phone 1) and Snapdragon 8 Gen 2 / SM8550 (Xperia 1 V), can expose battery, USB and wireless supply information via the power supply class. The generic provider handles exported attributes automatically. Exact availability depends on the firmware and kernel port.

Reference [Qualcomm battery manager driver](https://github.com/torvalds/linux/blob/master/drivers/power/supply/qcom_battmgr.c).

### PinePhone and PinePhone Pro

The original PinePhone uses an AXP803 PMIC with the Linux AXP20x family drivers. PinePhone Pro uses RK818. These can supply battery percentage, voltage, current and status through the generic power supply class when the corresponding drivers are available. Full input power requires a measured input rail. Physical testing on both devices is pending.

References [AXP803 Linux PMIC support](https://linux-sunxi.org/AXP803/PMIC_control_Linux) and [PinePhone Pro battery driver discussion](https://forum.pine64.org/showthread.php?pid=123810&tid=19577).

## Intel and AMD

Linux powercap exposes energy counters in microjoules under `/sys/class/powercap`, including RAPL on supported Intel and AMD CPUs. The provider measures the difference between successive samples divided by elapsed time, accounting for a single counter wrap using `max_energy_range_uj`. The first sample has no wattage.

An HP EliteDesk 800 G4 DM or an AMD Ryzen mini PC can show available CPU package and other RAPL domains when the kernel and permissions expose these counters. Access may be restricted to root. The default container stays unprivileged, and inaccessible counters appear without wattage. The platform domain (such as Intel `psys`), when available, is separately labelled.

References [Linux powercap framework](https://docs.kernel.org/power/powercap/powercap.html) and [AMD RAPL kernel support](https://git.zx2c4.com/linux-dev/commit/?id=43756a298928c9a4e8201baaeb205c0c103728af).

## Raspberry Pi and UPS

Raspberry Pi boards with external current/power monitors can expose them through hwmon. INA219, INA220, INA226 and related supported drivers report bus voltage, current and power on documented channels. Generic hwmon power channels are discovered dynamically. Their measurement scope depends on where the shunt is installed.

For UPS hardware with a Network UPS Tools (NUT) server, configure the optional environment variables:

```dotenv
NUT_ADDRESS=host.docker.internal:3493
NUT_UPS=my-ups
```

The UPS name can be omitted when the server lists exactly one device. The dashboard issues only LIST commands to discover UPS variables over TCP. It reads real input/output watts, voltage, current, UPS status and battery charge when available. The NUT server must allow read access from the dashboard's network. Authentication and UPS control commands are outside this implementation.

Some Waveshare UPS HATs expose INA219-compatible monitoring. UPS HAT (E) has a board-specific I2C protocol. PiJuice has its own software API. They can be monitored through an appropriate kernel hwmon driver or a NUT-compatible bridge when available. Direct vendor I2C access would require a separate provider and hardware validation.

References:

- [Linux hwmon interface](https://docs.kernel.org/hwmon/sysfs-interface.html)
- [INA2xx driver](https://docs.kernel.org/hwmon/ina2xx.html)
- [NUT user manual](https://networkupstools.org/docs/user-manual.chunked/ar01s02.html)
- [Waveshare UPS HAT (E)](https://docs.waveshare.com/UPS-HAT-E-Tutorials-Raspberry-Pi)
- [PiJuice software](https://github.com/PiSupply/PiJuice/blob/master/Software/README.md)

## GPU discovery

The GPU module discovers PCI graphics devices from DRM nodes and Qualcomm Adreno GPUs from the device tree and devfreq. It uses Linux PCI IDs and the Alpine hwdata PCI database to resolve graphics names, falling back to the actual PCI identifier. GPU devices are deduplicated by their canonical sysfs path.

Supported metrics depend on the driver. AMD amdgpu exposes activity, VRAM and hwmon temperature, power and frequency. Intel i915 and Xe expose available GT frequencies. Adreno supports frequency via devfreq and GPU temperature via the sensor associated with the device or the GPU thermal zone when there is one GPU.

On lavender, the GPU identifies as Adreno 512 with a maximum frequency of 588 MHz. The display controller is excluded. The current kernel does not expose GPU utilization, dedicated VRAM or GPU power through these interfaces.

References [AMDGPU thermal and power documentation](https://docs.kernel.org/gpu/amdgpu/thermal.html), [Linux devfreq](https://docs.kernel.org/driver-api/devfreq.html) and [hwdata](https://github.com/vcrhonek/hwdata).
