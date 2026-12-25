#!/usr/bin/env python3
"""Makes atc/ui/web/types.js, the sizes and shapes of aircraft types, from the
FAA Aircraft Characteristics Database (a work of the US Government):
https://www.faa.gov/airports/engineering/aircraft_char_database/aircraft_data

    pip install openpyxl
    python3 -I scripts/imagery/types.py aircraft_data.xlsx
"""
import os, re, sys, warnings
import openpyxl
warnings.filterwarnings('ignore')

FIGHTER = set('F16 F18H F18S F15 F22 F35 T38 T45 HAWK HAR AV8B F5 F14 F4 T2 A4 L39 L159 EUFI'.split())
REAR = re.compile(r'^(A10|CRJ.|E135|E145|E45X|MD8.|MD90|B712|DC9.*|F70|F100|F28|B72.|C25.|C5\d\d|C56X|C6..|C7[05]0|CL..|GL..|G1..|G2..|GA..|GALX|E50P|E55P|E545|E550|LJ..|LEG2|H25.|HDJT|HA4T|F2TH|F900|FA..|BE40|PRM1|ASTR|WW2.|PC24|SBR.|MU30|EA50|C17A|SF50|IL62|T154|YK42)$')
TTAIL = re.compile(r'^(BE20|BE30|B350|BE76|PC12|DH8.|AT..|P180|PA44|PA38|C17|C5M?|C5|B190|C130J|JS..|D328|E120)$')

w = openpyxl.load_workbook(sys.argv[1], data_only=True)['ACD_Data']
rows = w.iter_rows(values_only=True)
at = {n: i for i, n in enumerate(next(rows)) if n}
out = {}
for r in rows:
    v = lambda k: r[at[k]]
    t = str(v('ICAO_Code') or '').strip()
    span, length = v('Wingspan_ft_with_winglets_sharklets'), v('Length_ft')
    if not isinstance(span, (int, float)): span = v('Wingspan_ft_without_winglets_sharklets')
    kind = str(v('Physical_Class_Engine') or '')
    rotor = v('Rotor_Diameter_ft')
    heli = 'rotor' in str(v('Class') or '').lower() or 'heli' in str(v('Class') or '').lower()
    if heli and isinstance(rotor, (int, float)): span = rotor
    if not re.fullmatch(r'[A-Z0-9]{2,4}', t) or not all(isinstance(x, (int, float)) and x > 0 for x in (span, length)): continue
    n = int(v('Num_Engines')) if str(v('Num_Engines')).isdigit() else 2
    f = 'H' if heli else 'F' if t in FIGHTER else 'T' if t in ('MD11', 'DC10', 'L101', 'MD10', 'KC10') else ('R' if REAR.match(t) else 'J') if 'Jet' in kind else 'P'
    out[t] = f"{f}{n}{'t' if f == 'R' or TTAIL.match(t) else ''} {span:g} {length:g}"
p = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'atc', 'ui', 'web', 'types.js')
with open(p, 'w') as o:
    o.write('// Made by scripts/imagery/types.py from the FAA Aircraft Characteristics\n// Database: shape and number of engines, wingspan and length in feet.\n\nexport const TYPES = {\n')
    line = ''
    for t, x in sorted(out.items()):
        e = f"{t if not t[0].isdigit() else repr(t)}: '{x}', "
        if len(line) + len(e) > 118: o.write('  ' + line.rstrip() + '\n'); line = ''
        line += e
    o.write('  ' + line.rstrip() + '\n};\n')
print(len(out))
