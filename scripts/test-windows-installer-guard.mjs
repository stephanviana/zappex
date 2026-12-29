import { readFile } from 'node:fs/promises';
import { randomUUID } from 'node:crypto';
import { resolve } from 'node:path';
import { windowsCommand, windowsLiteral } from './windows-process.mjs';
if (!process.argv[2])
  throw Error('Informe o session.json de uma sessão isolada ativa.');
const receipt = JSON.parse(await readFile(resolve(process.argv[2]), 'utf8'));
if (!receipt.isolated) throw Error('O teste exige uma sessão isolada.');
const native = `using System; using System.Runtime.InteropServices;
public static class ZappexInstallerGuard {
 [DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true)]
 public static extern IntPtr CreateFileW(string path, uint access, uint sharing, IntPtr security, uint disposition, uint flags, IntPtr template);
 [DllImport("kernel32.dll", SetLastError=true)]
 public static extern bool CloseHandle(IntPtr handle);
}`;
console.log(
  await windowsCommand(
    [
      `Add-Type -TypeDefinition ${windowsLiteral(native)}`,
      `$process=Get-Process -Id ${receipt.pid} -ErrorAction Stop`,
      `if($process.Path -ine ${windowsLiteral(receipt.path)}){throw 'A identidade do processo não corresponde à sessão.'}`,
      `$handle=[ZappexInstallerGuard]::CreateFileW(${windowsLiteral(receipt.path)},0x40000000,7,[IntPtr]::Zero,3,0,[IntPtr]::Zero)`,
      '$failure=[Runtime.InteropServices.Marshal]::GetLastWin32Error()',
      'if($handle.ToInt64() -ne -1){[void][ZappexInstallerGuard]::CloseHandle($handle);throw "O executável ativo aceitou acesso de escrita."}',
      `if($failure -ne 32 -and $failure -ne 5){throw "Erro inesperado ao conferir executável ativo: $failure"}`,
      `$target=Join-Path $env:TEMP ${windowsLiteral('zappex-guard-' + randomUUID() + '.dat')}`,
      '[IO.File]::WriteAllText($target,"synthetic guard test")',
      '$before=(Get-FileHash -LiteralPath $target -Algorithm SHA256).Hash',
      '$handle=[ZappexInstallerGuard]::CreateFileW($target,0x40000000,7,[IntPtr]::Zero,3,0,[IntPtr]::Zero)',
      'if($handle.ToInt64() -eq -1){throw "O arquivo de teste não pôde ser aberto."}',
      '[void][ZappexInstallerGuard]::CloseHandle($handle)',
      '$after=(Get-FileHash -LiteralPath $target -Algorithm SHA256).Hash',
      'if($before -ne $after){throw "A verificação alterou o arquivo."}',
      '"Installer guard confirmed against the owned running executable. Idle file stayed unchanged."',
    ].join('; '),
  ),
);
