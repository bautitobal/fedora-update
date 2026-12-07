#!/usr/bin/env python3
"""Exercise the real binary on a private session bus, never real transactions.

Run on Fedora: dbus-run-session -- python3 tests/tray_smoke.py build/fedora-update
Requires python3-gobject-base. DNF, Flatpak, sudo and terminal are test doubles.
"""
import json
import os
from pathlib import Path
import pty
import select
import subprocess
import sys
import tempfile
import threading
import time
import unittest

CLI_ONLY = "--cli-only" in sys.argv
if CLI_ONLY:
    sys.argv.remove("--cli-only")
else:
    from gi.repository import Gio, GLib

BINARY = str(Path(sys.argv.pop(1)).resolve())
SERVICE = 'io.github.bautitobal.FedoraUpdate'
SNI = 'org.kde.StatusNotifierItem'
MENU = 'com.canonical.dbusmenu'


def eventually(check, timeout=10):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        try:
            result = check()
            if result:
                return result
        except GLib.Error:
            pass
        time.sleep(0.08)
    raise AssertionError('Timed out waiting for desktop state')


class TrayIntegration(unittest.TestCase):
    def test_desktop_and_cli(self):
        with tempfile.TemporaryDirectory(prefix='fedora-update-smoke-') as tmp:
            root = Path(tmp)
            bin_dir = root / 'bin'
            bin_dir.mkdir()
            mode = root / 'mode'
            mode.write_text('clean')
            commands = root / 'commands'
            terminal_args = root / 'terminal-args'
            helper = bin_dir / 'helper'
            helper.write_text('''#!/usr/bin/python3
import json, os, pathlib, sys, time
root = pathlib.Path(os.environ['FU_TEST_ROOT'])
name = pathlib.Path(sys.argv[0]).name
args = sys.argv[1:]
mode = (root/'mode').read_text()
if name == 'test-terminal':
    import fcntl
    lock = pathlib.Path(os.environ['XDG_CACHE_HOME'])/'fedora-update'/'operation.lock'
    with lock.open('r+') as f: fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
    (root/'terminal-args').write_text(json.dumps(args))
    if mode in ('held', 'held-error'):
        import pty, select, subprocess
        payload = args[args.index('-e') + 1:]
        master, slave = pty.openpty()
        child = subprocess.Popen(payload, stdin=slave, stdout=slave, stderr=slave)
        os.close(slave)
        os.write(master, b's\\n')
        output = bytearray()
        deadline = time.monotonic() + 10
        while time.monotonic() < deadline:
            if select.select([master], [], [], 0.1)[0]:
                try: output.extend(os.read(master, 65536))
                except OSError: break
                if 'Presioná Enter para cerrar' in output.decode(errors='replace'):
                    (root/'hold-waiting').touch()
                    break
            if child.poll() is not None: break
        if not (root/'hold-waiting').exists():
            print(output.decode(errors='replace'), file=sys.stderr)
            child.kill(); child.wait()
            sys.exit(91)
        deadline = time.monotonic() + 10
        while not (root/'release-terminal').exists() and time.monotonic() < deadline:
            time.sleep(0.02)
        os.write(master, b'\\n')
        status = child.wait(timeout=5)
        os.close(master)
        (root/'hold-closed').touch()
        sys.exit(status)
    elif mode == 'slow':
        while (root/'mode').read_text() == 'slow': time.sleep(0.02)
elif name == 'sudo' or (name == 'flatpak' and args[0] == 'update'):
    with (root/'commands').open('a') as f: f.write(json.dumps([name] + args) + '\\n')
    if mode == 'held-error' and name == 'sudo': sys.exit(1)
    if mode == 'held' and name == 'flatpak' and '--system' in args:
        (root/'mode').write_text('clean')
elif name == 'dnf5':
    if 'makecache' in args:
        print('Importing OpenPGP key 0xTEST: Fingerprint: TEST', flush=True)
        print('Trust this test key? [y/N]: ', end='', flush=True)
        if sys.stdin.readline().strip().lower() not in ('y', 'yes'): sys.exit(1)
        (root/'key-approved').touch()
        with (root/'commands').open('a') as f: f.write(json.dumps([name] + args) + '\\n')
    elif 'repo' in args:
        print(json.dumps([{'id':'updates','name':'Fedora Updates'},{'id':'rpmfusion-free','name':'RPM Fusion'}]))
    elif mode == 'slow':
        (root/'check-started').touch()
        time.sleep(30)
        print('{}')
    elif mode == 'key' and not (root/'key-approved').exists():
        print('Failed to download metadata for repository test: repomd.xml GPG signature verification error: Signing key not found',file=sys.stderr);sys.exit(1)
    elif mode == 'error':
        print('test repository is offline',file=sys.stderr);sys.exit(1)
    elif mode in ('updates', 'key', 'held', 'held-error'):
        print(json.dumps({'Upgrades':[{'name':'test-package','arch':'x86_64','evr':'2-1.fc45','repository':'rpmfusion-free'}]}));sys.exit(100)
    else: print('{}')
elif name == 'flatpak' and args[0] == 'remote-ls':
    if mode in ('updates', 'held', 'held-error'): print('app/org.test.App/x86_64/stable\\t2\\tflathub')
elif name == 'rpm': sys.exit(1)
elif name == 'uname': print('test-kernel')
else: sys.exit(90)
''')
            helper.chmod(0o755)
            for name in ('dnf5', 'flatpak', 'sudo', 'test-terminal', 'rpm', 'uname'):
                (bin_dir / name).symlink_to(helper)
            config = root / 'config with spaces.json'
            config.write_text(json.dumps({
                'interval': '1h', 'timeout': '10s', 'language': 'es',
                'terminal': [str(bin_dir / 'test-terminal'), '--new-window', '-e'],
                'flatpak': True, 'notifications': True,
            }))
            env = dict(os.environ, PATH=str(bin_dir) + ':' + os.environ['PATH'],
                       FU_TEST_ROOT=tmp, XDG_CACHE_HOME=str(root / 'cache'),
                       XDG_CONFIG_HOME=str(root / 'config'), LC_ALL='C')
            if CLI_ONLY:
                self.cli_checks(env, config, mode, commands, bin_dir)
                self.held_terminal_checks(env, config, mode, bin_dir)
                return
            bus = Gio.bus_get_sync(Gio.BusType.SESSION, None)
            registrations = []
            notifications = []
            watcher_xml = """<node><interface name='org.kde.StatusNotifierWatcher'>
                <method name='RegisterStatusNotifierItem'><arg type='s' direction='in'/></method>
                </interface></node>"""
            notify_xml = """<node><interface name='org.freedesktop.Notifications'>
                <method name='Notify'><arg type='s' direction='in'/><arg type='u' direction='in'/>
                <arg type='s' direction='in'/><arg type='s' direction='in'/><arg type='s' direction='in'/>
                <arg type='as' direction='in'/><arg type='a{sv}' direction='in'/><arg type='i' direction='in'/>
                <arg type='u' direction='out'/></method></interface></node>"""

            def watcher_call(conn, sender, path, interface, method, params, invocation):
                registrations.append(params.unpack()[0])
                invocation.return_value(None)

            def notify_call(conn, sender, path, interface, method, params, invocation):
                notifications.append(params.unpack()[4])
                invocation.return_value(GLib.Variant('(u)', (len(notifications),)))

            watcher_id = bus.register_object('/StatusNotifierWatcher', Gio.DBusNodeInfo.new_for_xml(watcher_xml).interfaces[0], watcher_call, None, None)
            notify_id = bus.register_object('/org/freedesktop/Notifications', Gio.DBusNodeInfo.new_for_xml(notify_xml).interfaces[0], notify_call, None, None)

            def dbus(method, params):
                return bus.call_sync('org.freedesktop.DBus', '/org/freedesktop/DBus',
                                     'org.freedesktop.DBus', method, params, None,
                                     Gio.DBusCallFlags.NONE, 3000, None)

            dbus('RequestName', GLib.Variant('(su)', ('org.kde.StatusNotifierWatcher', 4)))
            dbus('RequestName', GLib.Variant('(su)', ('org.freedesktop.Notifications', 4)))
            loop = GLib.MainLoop()
            loop_thread = threading.Thread(target=loop.run, daemon=True)
            loop_thread.start()
            err_file = (root / 'tray-stderr').open('w+')
            process = subprocess.Popen([BINARY, '--config', str(config), 'tray'], env=env,
                                       stdout=subprocess.DEVNULL, stderr=err_file)

            def call(path, interface, method, params=None):
                return bus.call_sync(SERVICE, path, interface, method, params, None,
                                     Gio.DBusCallFlags.NONE, 3000, None)

            def props():
                return call('/StatusNotifierItem', 'org.freedesktop.DBus.Properties',
                            'GetAll', GLib.Variant('(s)', (SNI,))).unpack()[0]

            def status_contains(value):
                return lambda: value in props()['ToolTip'][3]

            def check():
                call('/MenuBar', MENU, 'Event', GLib.Variant('(isvu)', (2, 'clicked', GLib.Variant('i', 0), 0)))

            try:
                eventually(lambda: registrations)
                self.assertEqual(registrations, [SERVICE])
                eventually(status_contains('Tu sistema está actualizado'))
                self.assertEqual(props()['Title'], 'fedora-update')
                self.assertEqual(props()['ToolTip'][2:], ('fedora-update', 'Tu sistema está actualizado'))
                initial = bytes(props()['IconPixmap'][0][2])
                self.assertEqual(len(initial), 64 * 64 * 4)
                self.assertFalse(notifications)
                layout = call('/MenuBar', MENU, 'GetLayout', GLib.Variant('(iias)', (0, -1, []))).unpack()[1]
                self.assertEqual([node[1]['label'] for node in layout[2]], ['Abrir actualizador', 'Buscar actualizaciones', 'Salir'])
                group = call('/MenuBar', MENU, 'GetGroupProperties', GLib.Variant('(aias)', ([1, 2, 3], []))).unpack()[0]
                self.assertEqual(len(group), 3)
                mode.write_text('updates')
                check()
                eventually(status_contains('3 actualizaciones disponibles'))
                attention = bytes(props()['IconPixmap'][0][2])
                self.assertNotEqual(initial, attention)
                self.assertIn(bytes([255, 234, 55, 64]), attention)
                eventually(lambda: len(notifications) == 1)
                check()
                time.sleep(0.8)
                self.assertEqual(len(notifications), 1)
                call('/StatusNotifierItem', SNI, 'Activate', GLib.Variant('(ii)', (0, 0)))
                eventually(terminal_args.exists)
                self.assertEqual(json.loads(terminal_args.read_text()), ['--new-window', '-e', BINARY, '--config', str(config), 'update', '--hold'])
                mode.write_text('error')
                time.sleep(0.3)
                check()
                eventually(status_contains('No se pudieron consultar'))
                self.assertNotIn('Tu sistema está actualizado', props()['ToolTip'][3])
                self.assertEqual(attention, bytes(props()['IconPixmap'][0][2]))
                mode.write_text('clean')
                check()
                eventually(status_contains('Tu sistema está actualizado'))
                self.assertEqual(initial, bytes(props()['IconPixmap'][0][2]))
                # Run the actual updater inside the simulated terminal. It
                # remains at --hold while the tray must refresh independently.
                for scenario in ('held', 'held-error'):
                    for marker in ('hold-waiting', 'hold-closed', 'release-terminal'):
                        (root / marker).unlink(missing_ok=True)
                    mode.write_text(scenario)
                    check()
                    eventually(status_contains('3 actualizaciones disponibles'))
                    self.assertEqual(attention, bytes(props()['IconPixmap'][0][2]))
                    call('/StatusNotifierItem', SNI, 'Activate', GLib.Variant('(ii)', (0, 0)))
                    eventually((root / 'hold-waiting').exists)
                    if scenario == 'held':
                        eventually(status_contains('Tu sistema está actualizado'), timeout=5)
                        self.assertEqual(initial, bytes(props()['IconPixmap'][0][2]))
                    else:
                        time.sleep(2.2)
                        self.assertTrue(status_contains('3 actualizaciones disponibles')())
                        self.assertEqual(attention, bytes(props()['IconPixmap'][0][2]))
                    self.assertEqual(props()['Title'], 'fedora-update')
                    self.assertEqual(props()['ToolTip'][2], 'fedora-update')
                    self.assertFalse((root / 'hold-closed').exists())
                    (root / 'release-terminal').touch()
                    eventually((root / 'hold-closed').exists)
                    time.sleep(0.2)
                commands.unlink()
                mode.write_text('clean')
                check()
                eventually(status_contains('Tu sistema está actualizado'))
                terminal_args.unlink()
                mode.write_text('slow')
                check()
                eventually((root / 'check-started').exists)
                call('/StatusNotifierItem', SNI, 'Activate', GLib.Variant('(ii)', (0, 0)))
                eventually(terminal_args.exists, timeout=5)
                mode.write_text('clean')
                time.sleep(0.3)
                check()
                eventually(status_contains('Tu sistema está actualizado'))
                dbus('ReleaseName', GLib.Variant('(s)', ('org.kde.StatusNotifierWatcher',)))
                time.sleep(0.2)
                dbus('RequestName', GLib.Variant('(su)', ('org.kde.StatusNotifierWatcher', 4)))
                eventually(lambda: len(registrations) == 2)
                duplicate = subprocess.run([BINARY, '--config', str(config), 'tray'], env=env, capture_output=True, timeout=5)
                self.assertEqual(duplicate.returncode, 1)
                self.assertIn(b'already running', duplicate.stderr)
                call('/MenuBar', MENU, 'EventGroup', GLib.Variant('(a(isvu))', ([(3, 'clicked', GLib.Variant('i', 0), 0)],)))
                self.assertEqual(process.wait(timeout=5), 0)
                self.cli_checks(env, config, mode, commands, bin_dir)
            finally:
                if process.poll() is None:
                    process.terminate()
                    process.wait(timeout=5)
                err_file.seek(0)
                stderr = err_file.read()
                err_file.close()
                loop.quit()
                loop_thread.join(timeout=2)
                bus.unregister_object(watcher_id)
                bus.unregister_object(notify_id)
                self.assertNotIn('GLib-CRITICAL', stderr)


    def held_terminal_checks(self, env, config, mode, bin_dir):
        import fcntl
        root = mode.parent
        cache = Path(env['XDG_CACHE_HOME']) / 'fedora-update'
        for scenario in ('held', 'held-error'):
            for marker in ('hold-waiting', 'hold-closed', 'release-terminal'):
                (root / marker).unlink(missing_ok=True)
            before = (cache / 'update-completed').read_text()
            mode.write_text(scenario)
            process = subprocess.Popen(
                [str(bin_dir / 'test-terminal'), '--new-window', '-e',
                 BINARY, '--config', str(config), 'update', '--hold'],
                env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
            )
            try:
                deadline = time.monotonic() + 10
                while not (root / 'hold-waiting').exists() and process.poll() is None and time.monotonic() < deadline:
                    time.sleep(0.02)
                self.assertTrue((root / 'hold-waiting').exists())
                self.assertIsNone(process.poll())
                self.assertNotEqual(before, (cache / 'update-completed').read_text())
                self.assertFalse((root / 'hold-closed').exists())
                with (cache / 'operation.lock').open('r+') as lock:
                    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
                self.assertEqual(mode.read_text(), 'clean' if scenario == 'held' else 'held-error')
            finally:
                (root / 'release-terminal').touch()
                out, err = process.communicate(timeout=5)
            self.assertEqual(process.returncode, 0 if scenario == 'held' else 1, (out, err))

    def cli_checks(self, env, config, mode, commands, bin_dir):
        mode.write_text('updates')
        result = subprocess.run([BINARY, '--config', str(config), 'check', '--json'], env=env, capture_output=True, timeout=10)
        self.assertEqual(result.returncode, 100, result.stderr)
        report = json.loads(result.stdout)
        self.assertEqual({p['scope'] for p in report['packages']}, {'rpm', 'user', 'system'})
        self.assertFalse(commands.exists())
        # Use a PTY for the actual interactive command. The sudo double
        # records argv and never executes the package manager.
        def interactive(answer):
            master, slave = pty.openpty()
            try:
                child = subprocess.Popen([BINARY, '--config', str(config), 'update'], env=env, stdin=slave, stdout=slave, stderr=slave)
                os.close(slave)
                prompts = list(answer) if isinstance(answer, list) else []
                if not prompts:
                    os.write(master, answer.encode() + b'\n')
                output = bytearray()
                deadline = time.monotonic() + 10
                while time.monotonic() < deadline:
                    readable, _, _ = select.select([master], [], [], 0.1)
                    if readable:
                        try:
                            chunk = os.read(master, 65536)
                        except OSError:
                            break
                        if not chunk:
                            break
                        output.extend(chunk)
                        if prompts and prompts[0][0] in output.decode():
                            _, reply = prompts.pop(0)
                            os.write(master, reply.encode() + b'\n')
                    elif child.poll() is not None:
                        break
                self.assertEqual(child.wait(timeout=2), 0, output.decode())
                return output.decode()
            finally:
                os.close(master)
        self.assertIn('cancelada', interactive('n'))
        self.assertFalse(commands.exists())
        self.assertIn('finalizaron correctamente', interactive('s'))
        applied = [json.loads(line) for line in commands.read_text().splitlines()]
        self.assertEqual(applied[0][0], 'sudo')
        self.assertEqual(applied[0][1:], ['--', str(bin_dir / 'dnf5'), 'upgrade', '--refresh'])
        self.assertEqual(applied[1:], [['flatpak', 'update', '--user'], ['flatpak', 'update', '--system']])
        mode.write_text('error')
        result = subprocess.run([BINARY, '--config', str(config), 'check', '--json'], env=env, capture_output=True, timeout=10)
        self.assertEqual(result.returncode, 1)
        self.assertTrue(json.loads(result.stdout)['errors'])
        mode.write_text('key')
        result = subprocess.run([BINARY, '--config', str(config), 'check', '--json'], env=env, capture_output=True, timeout=10)
        self.assertEqual(result.returncode, 1)
        self.assertTrue(json.loads(result.stdout)['dnf_needs_key_import'])
        before = len(commands.read_text().splitlines())
        self.assertIn('cancelada', interactive('n'))
        self.assertFalse((mode.parent / 'key-approved').exists())
        self.assertEqual(len(commands.read_text().splitlines()), before)
        output = interactive([
            ('¿Refrescar los metadatos', 's'),
            ('Trust this test key?', 'y'),
            ('¿Actualizar ahora?', 'n'),
        ])
        self.assertIn('cancelada', output)
        self.assertTrue((mode.parent / 'key-approved').exists())
        extra = [json.loads(line) for line in commands.read_text().splitlines()[before:]]
        self.assertEqual(len(extra), 1)
        self.assertEqual(extra[0][0], 'dnf5')
        self.assertEqual(extra[0][-2:], ['--refresh', 'makecache'])
        self.assertNotIn('--assumeno', extra[0])
        self.assertNotIn('--assumeyes', extra[0])
        mode.write_text('clean')
        result = subprocess.run([BINARY, '--config', str(config), 'check', '--json'], env=env, capture_output=True, timeout=10)
        self.assertEqual(result.returncode, 0)
        self.assertFalse(json.loads(result.stdout)['packages'])

if __name__ == '__main__':
    unittest.main()
