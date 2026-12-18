#!/bin/sh
# Prints this machine's GPUs, RAM and CPU as JSON for the fitcheck "Import" box.
# Usage: sh detect.sh        (needs nvidia-smi for NVIDIA GPUs; Linux for RAM/CPU)
gpus=""
if command -v nvidia-smi >/dev/null 2>&1; then
  gpus=$(nvidia-smi --query-gpu=name,memory.total --format=csv,noheader,nounits | awk -F', ' '{printf "%s{\"name\":\"%s\",\"vram_mib\":%s}", (NR>1?",":""), $1, $2}')
fi
ram=$(awk '/MemTotal/ {printf "%.1f", $2/1048576}' /proc/meminfo 2>/dev/null)
cpu=$(awk -F': ' '/model name/ {print $2; exit}' /proc/cpuinfo 2>/dev/null)
printf '{"gpus":[%s],"ram_gb":%s,"cpu":"%s"}\n' "$gpus" "${ram:-0}" "$cpu"
