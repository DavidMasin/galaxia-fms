import { checkCode } from '@/lib/certificate';
import { t } from '@/strings';
import { Txt } from './ui';

// The start of the field's certificate, to compare with the field's own screen. Nothing for a field without one.
export function CheckCode({ cert }: { cert: string | undefined }) {
  if (!cert) {
    return null;
  }
  return (
    <>
      <Txt tone="muted" testID="check-code">{t.login.checkCode(checkCode(cert))}</Txt>
      <Txt tone="muted" variant="small">{t.login.checkCodeHint}</Txt>
    </>
  );
}
