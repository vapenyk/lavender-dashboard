# Hardware sensors

Lavender discovers hardware sensors from the host's read-only sysfs mount. It groups hwmon channels by their kernel device and lists thermal zones together with their trip points. The Sensors page provides a device overview, search, and expandable channel details with units, thresholds and alarms.

## Sources and units

| Interface | Measurement |
| --- | --- |
| `tempN_input` | Temperature, millidegrees Celsius |
| `fanN_input` | Fan speed, RPM |
| `inN_input` | Voltage, millivolts |
| `currN_input` | Current, milliamps |
| `powerN_input` / `powerN_average` | Power, microwatts |
| `energyN_input` | Cumulative energy, microjoules |
| `humidityN_input` | Relative humidity, thousandths of a percent |
| `pwmN` | Fan duty, 0–255 converted to percent |
| `freqN_input` | Frequency, Hz |
| `intrusionN_alarm` | Chassis intrusion status |
| `thermal_zone*/temp` | Temperature, millidegrees Celsius |

The scanner uses the channel's exported label when available. Devices appear automatically as the kernel exposes them. Thermal zone wrappers exported by hwmon are deduplicated against their canonical thermal device, preserving the richer thermal trip-point metadata.

The host CPU temperature summary uses CPU thermal zones or available CPU-specific hwmon drivers, including Intel coretemp and AMD k10temp. The Resources page retains per-core usage, memory, disk and GPU metrics.

## Limits and alarms

Channel and threshold alarms take precedence over numeric comparisons. When a threshold is available without an alarm attribute, the collector can compare the corresponding live reading against that limit. Sensor faults invalidate the reading. A fan at zero RPM is a valid measurement when its kernel-provided limits and alarms permit stopped operation. Hot and critical thermal trip points trigger warnings and critical alerts respectively. Passive and active cooling trip points are displayed as informational limits.

The Linux power supply hwmon bridge maps temperature alarm attributes to alert thresholds in millidegrees Celsius. The scanner detects the power supply subsystem and applies those thresholds to the measured temperature. Other hwmon alarm attributes are interpreted as boolean values.

Sensors expose kernel-reported readings. Motherboard voltage scaling and labels configured through libsensors may require board-specific calibration. The Power page provides normalized device-specific readings, including the Qualcomm RRADC fallback for chargers reporting zero current and voltage while full.

All access is read-only. The collector does not discover or load kernel modules, change fan controls, clear alarms, or probe I2C buses. Sensor history and external NVIDIA management utilities are outside the current implementation. Supported NVIDIA kernel hwmon channels are discovered through the same generic scanner.

## References

- [Linux hwmon attribute specification](https://docs.kernel.org/hwmon/sysfs-interface.html)
- [Power supply hwmon bridge](https://github.com/torvalds/linux/blob/master/drivers/power/supply/power_supply_hwmon.c)
- [Linux thermal sysfs interface](https://docs.kernel.org/driver-api/thermal/sysfs-api.html)
- [AMD GPU thermal and power interfaces](https://docs.kernel.org/gpu/amdgpu/thermal.html)
- [Cockpit Sensors](https://github.com/ocristopfer/cockpit-sensors), inspiration for the device overview
