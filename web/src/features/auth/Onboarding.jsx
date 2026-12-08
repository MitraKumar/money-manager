import { useRef, useState } from 'react';
import { Button } from '@astryxdesign/core/Button';
import { Card } from '@astryxdesign/core/Card';
import { VStack } from '@astryxdesign/core/Layout';
import { Heading, Text } from '@astryxdesign/core/Text';

const currencyNames = new Intl.DisplayNames(['en'], { type: 'currency' });
const currencies = Intl.supportedValuesOf('currency');
const canonicalTimezone = (zone) => zone === 'Asia/Calcutta' ? 'Asia/Kolkata' : zone;
const browserTimezone = canonicalTimezone(Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC');
const timezones = [...new Set(['UTC', browserTimezone, ...Intl.supportedValuesOf('timeZone').map(canonicalTimezone)])].sort();

export default function Onboarding({ savePreferences, signOut }) {
  const [currency, setCurrency] = useState('');
  const [timezone, setTimezone] = useState(browserTimezone);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const inFlight = useRef(false);

  async function submit(event) {
    event.preventDefault();
    if (!currency || inFlight.current) return;
    inFlight.current = true;
    setSaving(true);
    setError('');
    try {
      await savePreferences({ currency, timezone });
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : 'Could not save. Try again.');
    } finally {
      inFlight.current = false;
      setSaving(false);
    }
  }

  return (
    <Card padding={8} width="100%">
      <form onSubmit={submit} aria-label="Ledger setup">
        <VStack gap={4} hAlign="stretch">
          <Heading level={2}>Set up your ledger</Heading>
          <Text>Choose the currency and time zone for your transactions. Currency stays fixed once you create an account.</Text>
          <label htmlFor="ledger-currency">Ledger currency</label>
          <select style={{ width: '100%' }} id="ledger-currency" value={currency} onChange={(event) => setCurrency(event.target.value)} required disabled={saving}>
            <option value="">Choose a currency</option>
            {currencies.map((code) => <option key={code} value={code}>{code} - {currencyNames.of(code)}</option>)}
          </select>
          <label htmlFor="ledger-timezone">Accounting time zone</label>
          <select style={{ width: '100%' }} id="ledger-timezone" value={timezone} onChange={(event) => setTimezone(event.target.value)} disabled={saving}>
            {timezones.map((zone) => <option key={zone} value={zone}>{zone.replaceAll('_', ' ')}</option>)}
          </select>
          {error && <p role="alert">{error}</p>}
          <Button label="Continue to accounts" type="submit" variant="primary" isLoading={saving} />
          {signOut}
        </VStack>
      </form>
    </Card>
  );
}
