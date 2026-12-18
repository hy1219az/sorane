#!/usr/bin/env python3
"""Restore a .thrift for the in-scope method set from linejs's machine-readable
definition (packages/types/thrift.ts exported as thrift-def.json).

Output: thrift/line_restored.thrift + thrift/restoration-report.json
The set is PROVISIONAL (scope re-inventory in progress on another track).
"""
import json, sys, collections

T = json.load(open('thrift-def.json'))

TYPEMAP = {2: 'bool', 3: 'byte', 4: 'double', 6: 'i16', 8: 'i32', 10: 'i64', 11: 'string'}

def is_enum(name):
    return isinstance(T.get(name), dict)

def type_str(d):
    """Render a field descriptor (excluding fid/name) as a thrift type."""
    if 'struct' in d:
        return d['struct']
    if 'list' in d:
        return 'list<%s>' % elem_str(d['list'], d)
    if 'set' in d:
        return 'set<%s>' % elem_str(d['set'], d)
    if 'map' in d:
        return 'map<%s, %s>' % (elem_str(d['key'], d), elem_str(d['map'], d))
    t = d.get('type')
    if t == 11 and d.get('binary'):
        return 'binary'
    return TYPEMAP[t]

def elem_str(e, parent):
    if isinstance(e, int):
        if e == 11 and parent.get('binary'):
            return 'binary'
        return TYPEMAP[e]
    return e  # named type (struct or enum)

# The 3.6.13 def's getRecentFriendRequests_args is corrupt (carries the
# result's success field and an undefined placeholder type "uh").
# Restored from line.thrift, which has the correct definition.
T['getRecentFriendRequests_args'] = [
    {"fid": 1, "name": "syncReason", "struct": "Pb1_V7"},
]

# ---- in-scope method set (provisional) ----
SERVICES = {
    'TalkService': dict(path='/S4', prefix='', methods=[
        'getProfile', 'getAllChatMids', 'getChats', 'getMessageBoxes',
        'getPreviousMessagesV2WithRequest', 'getRecentMessagesV2', 'fetchOperations',
        'sendMessage', 'react', 'cancelReaction', 'unsendMessage', 'sendChatChecked',
        'acceptChatInvitation', 'acceptChatInvitationByTicket', 'rejectChatInvitation',
        'deleteSelfFromChat',
        'getSettingsAttributes2', 'updateSettingsAttributes2', 'updateProfileAttributes',
        'getChatRoomBGMs', 'getBlockedContactIds', 'blockContact', 'unblockContact',
        'createChatRoomAnnouncement', 'getFriendRequests', 'getRecentFriendRequests',
        'getE2EEPublicKey', 'getE2EEGroupSharedKey', 'getLastE2EEGroupSharedKey',
        'getLastE2EEPublicKeys',
    ]),
    'RelationService': dict(path='/RE4', prefix='', methods=[
        'getContactsV3', 'getUserFriendIds', 'getContactCalendarEvents', 'addFriendByMid',
    ]),
    'AccessTokenRefreshService': dict(path='/EXT/auth/tokenrefresh/v1', prefix='', methods=[
        'refresh',
    ]),
    'SecondaryQrCodeLoginService': dict(path='/acct/lgn/sq/v1', prefix='', methods=[
        'createSession', 'verifyQrCode',
    ]),
}

missing = []
present = []
for svc, spec in SERVICES.items():
    for m in spec['methods']:
        key = spec['prefix'] + m
        if key + '_args' in T and key + '_result' in T:
            present.append((svc, m, key))
        else:
            missing.append((svc, m, key))

# ---- transitive closure of named types ----
needed = set()
def visit_type(d):
    if 'struct' in d:
        visit_named(d['struct'])
    for k in ('list', 'set', 'map', 'key'):
        e = d.get(k)
        if isinstance(e, str):
            visit_named(e)

def visit_named(name):
    if name in needed:
        return
    needed.add(name)
    v = T.get(name)
    if isinstance(v, list):
        for f in v:
            visit_type(f)

for svc, m, key in present:
    visit_named(key + '_args')
    visit_named(key + '_result')

# Names referenced by the def but absent from it (obfuscated leftovers).
# Resolved against chrline.thrift, which carries the same types unobfuscated.
ALIASES = {
    'Pb1_EnumC13096n3': 'ContactCalendarEventType',
}

def load_chrline_enum(name):
    import re
    txt = open('/home/user/workspace/research_notes/linejs/resources/line/chrline.thrift').read()
    m = re.search(r'enum %s \{(.*?)\}' % name, txt, re.S)
    vals = {}
    for line in m.group(1).splitlines():
        mm = re.match(r'\s*(\w+) = (\d+);', line)
        if mm:
            vals[mm.group(2)] = mm.group(1)
    return vals

for alias, real in ALIASES.items():
    if alias in needed and real not in T:
        T[real] = load_chrline_enum(real)
    # rewrite references
    for name, v in list(T.items()):
        if isinstance(v, list):
            for f in v:
                for k in ('struct', 'list', 'set', 'map', 'key'):
                    if f.get(k) == alias:
                        f[k] = real
    needed.discard(alias)
    if alias in needed:
        needed.remove(alias)
    needed.add(real)

undefined = [n for n in needed if n not in T]
if undefined:
    print('WARNING undefined types remain:', undefined)

# ---- emit thrift ----
out = []
out.append('// Restored Thrift definitions for the in-scope LINE daemon method set.')
out.append('// Source of record: linejs packages/types/thrift.ts (v3.6.13 def),')
out.append('// cross-checked against chrline.thrift/line.thrift and the APK baseline.')
out.append('// PROVISIONAL set: scope re-inventory in progress (2026-12-18).')
out.append('namespace go linedaemon.thrift.line')
out.append('')

enums = sorted(n for n in needed if is_enum(n))
structs = sorted(n for n in needed if isinstance(T.get(n), list))
for name in enums:
    out.append('enum %s {' % name)
    for val, label in sorted(T[name].items(), key=lambda kv: int(kv[0])):
        out.append('    %s = %s;' % (label, val))
    out.append('}')
    out.append('')
for name in structs:
    out.append('struct %s {' % name)
    for f in T[name]:
        out.append('    %s: %s %s;' % (f['fid'], type_str(f), f['name']))
    out.append('}')
    out.append('')

for svc, spec in SERVICES.items():
    ms = [(m, spec['prefix'] + m) for (s, m, k) in present if s == svc for _ in [0] if k == spec['prefix'] + m]
    if not ms:
        continue
    out.append('// endpoint path: %s' % spec['path'])
    out.append('service %s {' % svc)
    for m, key in [(mm, kk) for (s, mm, kk) in present if s == svc]:
        res = T[key + '_result']
        succ = next((f for f in res if f['fid'] == 0), None)
        ret = type_str(succ) if succ else 'void'
        args = ', '.join('%s: %s %s' % (f['fid'], type_str(f), f['name']) for f in T[key + '_args'])
        out.append('    %s %s(%s);' % (ret, m, args))
    out.append('}')
    out.append('')

open('thrift/line_restored.thrift', 'w').write('\n'.join(out))
report = dict(present=[p[2] for p in present], missing=[p[2] for p in missing],
              types=len(needed), enums=len(enums), structs=len(structs))
json.dump(report, open('thrift/restoration-report.json', 'w'), indent=1)
print('methods present:', len(present), 'missing:', len(missing), missing)
print('types in closure:', len(needed), '(enums', len(enums), 'structs', len(structs), ')')
