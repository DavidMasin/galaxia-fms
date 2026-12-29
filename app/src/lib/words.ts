// Turns the field's values into words and times people read.

export function timeOfDay(iso: string | null | undefined): string {
  const date = iso ? new Date(iso) : null;
  if (date === null || Number.isNaN(date.getTime()) || date.getFullYear() < 2000) {
    return '';
  }
  return `${date.getHours()}:${String(date.getMinutes()).padStart(2, '0')}`;
}

// The time alone for today, and the day before it otherwise.
export function dayAndTime(iso: string | null | undefined, now = new Date()): string {
  const time = timeOfDay(iso);
  const date = new Date(iso ?? 0);
  return time === '' || date.toDateString() === now.toDateString() ? time : `${date.getDate()}.${date.getMonth() + 1}. ${time}`;
}

export function ago(iso: string | null | undefined, now = Date.now()): string {
  const time = iso ? new Date(iso).getTime() : NaN;
  if (Number.isNaN(time) || time < 946684800000) {
    return 'never';
  }
  const seconds = Math.max(0, Math.round((now - time) / 1000));
  if (seconds < 60) {
    return 'just now';
  }
  const [amount, unit] = seconds < 3600 ? [seconds / 60, 'minute'] : seconds < 86400
    ? [seconds / 3600, 'hour'] : [seconds / 86400, 'day'];
  const whole = Math.floor(amount);
  return `${whole} ${unit}${whole === 1 ? '' : 's'} ago`;
}

export function count(amount: number, one: string, many = `${one}s`): string {
  return `${amount} ${amount === 1 ? one : many}`;
}

// The FMS's reasons start with a small letter, because its pages put them in the middle of a sentence.
export function sentence(text: string): string {
  const trimmed = text.trim();
  return trimmed === '' ? '' : trimmed[0].toUpperCase() + trimmed.slice(1) + (/[.!?]$/.test(trimmed) ? '' : '.');
}
