# SPDX-License-Identifier: Apache-2.0
import sys
from pathlib import Path

HOSTED = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(HOSTED))
sys.path.insert(0, str(HOSTED.parent))
