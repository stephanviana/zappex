export type DiagnosticAction = 'connections' | 'library' | 'settings';
export interface DiagnosticCheck {
  id: string;
  label: string;
  state: 'ok' | 'warning' | 'error' | 'info';
  summary: string;
  detail: string;
  action?: DiagnosticAction;
}
export interface DiagnosticReport {
  checkedAt: number;
  platform: string;
  checks: DiagnosticCheck[];
}
export function exportDiagnostics(report: DiagnosticReport): string {
  return JSON.stringify(
    {
      application: 'Zappex',
      version: __APP_VERSION__,
      checkedAt: report.checkedAt,
      platform: report.platform,
      checks: report.checks.map(({ id, label, state, summary, detail }) => ({
        id,
        label,
        state,
        summary,
        detail,
      })),
    },
    null,
    2,
  );
}
