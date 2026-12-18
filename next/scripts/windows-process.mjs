import { basename } from 'node:path';
import { setTimeout, clearTimeout } from 'node:timers';
import { Buffer } from 'node:buffer';
import { execFile, spawn } from 'node:child_process';
import { promisify } from 'node:util';

const executeFile = promisify(execFile);
const powershell =
  process.env.FLOW_POWERSHELL ??
  '/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe';
export const windowsLiteral = (value) =>
  `'${String(value).replaceAll("'", "''")}'`;

export async function windowsPath(path) {
  if (process.platform === 'win32') return path;
  return (await executeFile('wslpath', ['-w', path])).stdout.trim();
}

export async function windowsCommand(program, { onStdout } = {}) {
  const command = `$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'; try { ${program}; exit 0 } catch { [Console]::Error.WriteLine($_.Exception.Message); exit 1 }`;
  const execution = executeFile(
    process.platform === 'win32' ? 'powershell.exe' : powershell,
    [
      '-NoProfile',
      '-NonInteractive',
      '-EncodedCommand',
      Buffer.from(command, 'utf16le').toString('base64'),
    ],
    { maxBuffer: 1024 * 1024 },
  );
  if (onStdout) execution.child.stdout.on('data', onStdout);
  const result = await execution.catch((error) => {
    throw Error(
      (error.stderr || 'Windows command failed')
        .split('#< CLIXML')[0]
        .trim()
        .slice(0, 1200),
    );
  });
  return result.stdout.trim();
}

export async function launchWindows(
  executable,
  session,
  frontend,
  debugPort,
  environment = {},
) {
  const path = await windowsPath(executable);
  const stdout = await windowsPath(`${session}/windows.stdout.log`);
  const stderr = await windowsPath(`${session}/windows.stderr.log`);
  const assignments = Object.entries(environment).map(([key, value]) => {
    if (!/^[A-Z_]+$/.test(key))
      throw Error('Invalid Windows environment variable');
    return `$env:${key}=${windowsLiteral(value)}`;
  });
  const reply = await launchAndReadIdentity(
    [
      ...assignments,
      `$env:FRONTEND_DEVSERVER_URL=${windowsLiteral(frontend)}`,
      `$env:FLASHFLOW_NEXT_DEBUG_PORT=${windowsLiteral(debugPort)}`,
      `$env:FLASHFLOW_NEXT_WEBVIEW_PROFILE=Join-Path $env:TEMP ${windowsLiteral(`flashflow-${basename(session)}`)}`,
      `$process=Start-Process -FilePath ${windowsLiteral(path)} -WorkingDirectory ([IO.Path]::GetDirectoryName(${windowsLiteral(path)})) -RedirectStandardOutput ${windowsLiteral(stdout)} -RedirectStandardError ${windowsLiteral(stderr)} -PassThru`,
      '$process | Select-Object Id,Path | ConvertTo-Json -Compress',
    ].join('; '),
  );
  const processInfo = JSON.parse(reply);
  if (
    !Number.isInteger(processInfo.Id) ||
    processInfo.Path.toLowerCase() !== path.toLowerCase()
  )
    throw Error('Windows process identity was not confirmed');
  return { pid: processInfo.Id, path };
}

function ownedProcess(processInfo) {
  return `$process=Get-Process -Id ${processInfo.pid} -ErrorAction SilentlyContinue; if ($process -and $process.Path -ieq ${windowsLiteral(processInfo.path)})`;
}

export async function stopWindows(processInfo) {
  await windowsCommand(
    `${ownedProcess(processInfo)} { [void]$process.CloseMainWindow(); if (-not $process.WaitForExit(2500)) { $process.Kill(); $process.WaitForExit() } }`,
  );
}

export async function isWindowsRunning(processInfo) {
  return (
    (await windowsCommand(`${ownedProcess(processInfo)} { 'running' }`)) ===
    'running'
  );
}

// Redirected Windows children can keep PowerShell's pipe open after it prints
// their PID. Read the identity as soon as it arrives, without waiting for EOF.
async function launchAndReadIdentity(program) {
  const command = `$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'; try { ${program}; exit 0 } catch { [Console]::Error.WriteLine($_.Exception.Message); exit 1 }`;
  const child = spawn(
    process.platform === 'win32' ? 'powershell.exe' : powershell,
    [
      '-NoProfile',
      '-NonInteractive',
      '-EncodedCommand',
      Buffer.from(command, 'utf16le').toString('base64'),
    ],
    { stdio: ['ignore', 'pipe', 'pipe'] },
  );
  return new Promise((resolveIdentity, reject) => {
    let output = '';
    let error = '';
    const timeout = setTimeout(
      () =>
        reject(
          Error(
            'Windows process identity was not received. Check the dev logs before retrying.',
          ),
        ),
      30000,
    );
    child.stdout.on('data', (chunk) => {
      output += chunk;
      const line = output
        .split(/\r?\n/)
        .find((entry) => entry.startsWith('{') && entry.endsWith('}'));
      if (line) {
        clearTimeout(timeout);
        resolveIdentity(line);
      }
    });
    child.stderr.on('data', (chunk) => {
      error += chunk;
    });
    child.once('error', (cause) => {
      clearTimeout(timeout);
      reject(cause);
    });
    child.once('exit', (code) => {
      clearTimeout(timeout);
      if (code !== 0)
        reject(Error(error || `Windows launcher exited (${code})`));
    });
  });
}
