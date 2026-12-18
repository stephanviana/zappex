import { readFile, readdir, stat } from 'node:fs/promises';
import { resolve } from 'node:path';
import { projectRoot } from './build-windows.mjs';
import { windowsCommand, windowsLiteral } from './windows-process.mjs';

const sessions = [];
for (const directory of await readdir(resolve(projectRoot, '.cache'))) {
  if (!directory.startsWith('dev-')) continue;
  const file = resolve(projectRoot, '.cache', directory, 'session.json');
  try {
    sessions.push({ file, at: (await stat(file)).mtimeMs });
  } catch {
    /* Incomplete startup. */
  }
}
sessions.sort((a, b) => b.at - a.at);
if (!sessions.length) throw Error('Start the Windows development bridge first');
const session = JSON.parse(await readFile(sessions[0].file, 'utf8'));
const initialize = JSON.stringify({
  jsonrpc: '2.0',
  id: 1,
  method: 'initialize',
  params: { protocolVersion: '2025-11-25' },
});
const list = JSON.stringify({
  jsonrpc: '2.0',
  id: 2,
  method: 'tools/list',
  params: {},
});
console.log(
  await windowsCommand(
    [
      '$start=New-Object Diagnostics.ProcessStartInfo',
      `$start.FileName=${windowsLiteral(session.path)}`,
      "$start.Arguments='--mcp'",
      '$start.UseShellExecute=$false',
      '$start.CreateNoWindow=$true',
      '$start.RedirectStandardInput=$true',
      '$start.RedirectStandardOutput=$true',
      '$start.RedirectStandardError=$true',
      '$process=New-Object Diagnostics.Process',
      '$process.StartInfo=$start',
      '[void]$process.Start()',
      '$output=$process.StandardOutput.ReadToEndAsync()',
      '$errors=$process.StandardError.ReadToEndAsync()',
      `$process.StandardInput.WriteLine(${windowsLiteral(initialize)})`,
      `$process.StandardInput.WriteLine(${windowsLiteral(list)})`,
      '$process.StandardInput.Close()',
      'if(-not $process.WaitForExit(15000)){$process.Kill();throw "MCP process did not exit after EOF"}',
      'if($process.ExitCode -ne 0){throw $errors.Result}',
      '$replies=@($output.Result.Split([char]10,[StringSplitOptions]::RemoveEmptyEntries) | ForEach-Object { $_ | ConvertFrom-Json })',
      '$hello=$replies | Where-Object { $_.id -eq 1 }',
      '$tools=$replies | Where-Object { $_.id -eq 2 }',
      'if($hello.result.serverInfo.name -ne "flashflow" -or $tools.result.tools.Count -ne 46){throw "Unexpected embedded MCP response"}',
      '@{server=$hello.result.serverInfo.name;tools=$tools.result.tools.Count;exitCode=$process.ExitCode} | ConvertTo-Json -Compress',
    ].join('; '),
  ),
);
