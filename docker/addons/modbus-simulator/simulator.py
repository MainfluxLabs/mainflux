# Copyright (c) Mainflux
# SPDX-License-Identifier: Apache-2.0

import asyncio
import random
import struct
import threading
import time

from pymodbus.datastore import ModbusSequentialDataBlock, ModbusServerContext, ModbusSlaveContext
from pymodbus.server import ModbusTcpServer

coils = ModbusSequentialDataBlock(0, [False] * 100)
discrete_inputs = ModbusSequentialDataBlock(0, [False] * 100)
holding_registers = ModbusSequentialDataBlock(0, [0] * 100)
input_registers = ModbusSequentialDataBlock(0, [0] * 100)
context = ModbusServerContext(
    slaves=ModbusSlaveContext(co=coils, di=discrete_inputs, hr=holding_registers, ir=input_registers),
    single=True,
)


def reorder(data, order):
    if order == "DCBA":
        return data[::-1]
    if order == "CDAB":
        return data[2:4] + data[0:2]
    if order == "BADC":
        return bytes([data[1], data[0], data[3], data[2]])
    return data


def words(fmt, value, order="ABCD"):
    data = reorder(struct.pack(fmt, value), order)
    return list(struct.unpack(f">{len(data) // 2}H", data))


def text(value, registers):
    data = value.encode().ljust(registers * 2, b"\x00")
    return list(struct.unpack(f">{registers}H", data))


# ModbusSequentialDataBlock offsets addresses by one, so values are set at address + 1.
def update():
    energy = 0
    uptime = 0
    while True:
        energy += random.randint(10, 100)
        uptime += 5
        holding_registers.setValues(1,
            words(">f", random.uniform(15, 35))              # 0-1: oil_temperature, float32
            + words(">H", random.randint(30, 89))            # 2: cabinet_humidity, uint16
            + words(">H", random.randint(980, 1039))         # 3: line_pressure, uint16
            + words(">H", random.randint(400, 1599))         # 4: tank_level, uint16
            + words(">f", random.uniform(3, 4), "CDAB")      # 5-6: supply_voltage, float32
            + words(">f", random.uniform(0, 2), "DCBA")      # 7-8: motor_current, float32
            + words(">H", random.randint(0, 99))             # 9: ups_charge, uint16
            + words(">h", random.randint(-99, -40))          # 10: drive_torque, int16
            + words(">I", energy, "BADC")                    # 11-12: meter_energy, uint32
            + words(">i", random.randint(-1000, 1000))       # 13-14: offset, int32
            + words(">H", random.randint(0, 1))              # 15: enabled, bool
            + text("SIM-0001", 4)                            # 16-19: serial, string
        )
        input_registers.setValues(1,
            words(">f", random.uniform(49.8, 50.2))          # 0-1: frequency, float32
            + words(">H", random.randint(80, 100))           # 2: power_factor, uint16
            + words(">I", uptime)                            # 3-4: uptime, uint32
            + words(">h", random.randint(-100, 400))         # 5: ambient, int16
        )
        coils.setValues(1, [random.random() < 0.5 for _ in range(3)])            # 0-2: relays
        discrete_inputs.setValues(1, [random.random() < 0.2 for _ in range(3)])  # 0-2: inputs
        time.sleep(5)


# The modbus service limits the request rate per port, so the same registers are served on a port
# per device.
PORTS = range(5020, 5050)


async def serve():
    servers = [ModbusTcpServer(context, address=("0.0.0.0", port)) for port in PORTS]
    await asyncio.gather(*(server.serve_forever() for server in servers))


threading.Thread(target=update, daemon=True).start()
asyncio.run(serve())
