'use client';

import Alert from '@mui/material/Alert';
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Card from '@mui/material/Card';
import CardContent from '@mui/material/CardContent';
import Stack from '@mui/material/Stack';
import TextField from '@mui/material/TextField';
import Typography from '@mui/material/Typography';
import { useCallback, useState } from 'react';
import { api } from '../lib/api';
import { when } from '../lib/format';
import { ConfirmDialog } from './ConfirmDialog';
import { PageContainer } from './PageContainer';
import { PageHeader } from './PageHeader';
import { EmptyState, LoadingState } from './States';
import { useLoad } from './useLoad';

const FIELDS = [
  ['title', 'Title', 'text'],
  ['organizer', 'Organizer', 'text'],
  ['venue_name', 'Venue', 'text'],
  ['venue_address', 'Venue address', 'text'],
  ['description', 'Description', 'text'],
  ['starts_at', 'Starts (UTC, ISO 8601)', 'text'],
  ['doors_at', 'Doors open (UTC, optional)', 'text'],
  ['time_zone', 'Time zone', 'text'],
  ['sale_opens_at', 'Sale opens (UTC)', 'text'],
  ['sale_closes_at', 'Sale closes (UTC)', 'text'],
  ['max_per_order', 'Tickets per order', 'number'],
  ['min_age', 'Minimum age', 'number'],
  ['price_minor', 'Price (paisa)', 'number'],
  ['fee_minor', 'Fee (paisa)', 'number'],
];

function toForm(data) {
  const e = data.event;
  const tier = data.tiers[0];
  return {
    title: e.title, organizer: e.organizer, venue_name: e.venue_name, venue_address: e.venue_address,
    description: e.description, lineup: e.lineup.join(', '), starts_at: e.starts_at, doors_at: e.doors_at ?? '',
    time_zone: e.time_zone, sale_opens_at: e.sale_opens_at, sale_closes_at: e.sale_closes_at,
    max_per_order: e.max_per_order, min_age: e.min_age, price_minor: tier.price_minor, fee_minor: tier.fee_minor,
  };
}

export function EventEditor({ me }) {
  const slug = me.events[0]?.slug;
  const load = useCallback(() => (slug ? api.event(slug) : Promise.resolve(null)), [slug]);
  const { data, error, reload } = useLoad(load);
  if (data) return <Editor slug={slug} data={data} reload={reload} />;
  let body = <LoadingState />;
  if (!slug) body = <EmptyState title="There is no event yet." />;
  else if (error) body = <Alert severity="error">{error}</Alert>;
  return (
    <PageContainer>
      <PageHeader title="Event" />
      {body}
    </PageContainer>
  );
}

function Editor({ slug, data, reload }) {
  const [form, setForm] = useState(() => toForm(data));
  const [capacity, setCapacity] = useState(String(data.event.capacity));
  const [notice, setNotice] = useState(null);
  const [busy, setBusy] = useState(false);
  const [confirmPublish, setConfirmPublish] = useState(false);

  const runAction = async (work, done) => {
    setBusy(true);
    try {
      await work();
      setNotice({ severity: 'success', text: done });
      reload();
    } catch (err) {
      setNotice({ severity: 'error', text: err.message });
    } finally {
      setBusy(false);
    }
  };
  const run = (work, done) => (e) => {
    e.preventDefault();
    return runAction(work, done);
  };
  const save = run(async () => {
    const lineup = form.lineup.split(',').map((s) => s.trim()).filter(Boolean);
    const numbers = Object.fromEntries(['max_per_order', 'min_age', 'price_minor', 'fee_minor'].map((k) => [k, Number(form[k])]));
    await api.updateEvent(slug, { ...form, ...numbers, doors_at: form.doors_at || null, lineup });
  }, 'Saved. Pricing, limits, and sale windows apply immediately; publish to update the buyer page.');
  const resize = run(() => api.setCapacity(slug, Number(capacity)), 'Capacity updated.');
  const publish = async () => {
    await runAction(() => api.publish(slug), 'Published.');
    setConfirmPublish(false);
  };
  const e = data.event;

  return (
    <PageContainer>
      <PageHeader
        title="Event"
        subtitle={e.status === 'published' ? `Published revision ${e.published_revision}, ${when(e.published_at)}` : 'Not published'}
        actions={
          <Button variant="contained" disabled={busy} onClick={() => setConfirmPublish(true)}>
            Publish to the buyer site
          </Button>
        }
      />
      {notice && (
        <Alert severity={notice.severity} role={notice.severity === 'error' ? 'alert' : 'status'} sx={{ mb: 3 }}>
          {notice.text}
        </Alert>
      )}
      <ConfirmDialog
        open={confirmPublish}
        title="Publish to the buyer site"
        confirmLabel="Publish"
        busy={busy}
        onClose={() => setConfirmPublish(false)}
        onConfirm={publish}
      >
        <Typography>This writes the current event details to the live buyer site.</Typography>
      </ConfirmDialog>
      <Stack direction={{ xs: 'column', lg: 'row' }} sx={{ gap: 3, alignItems: 'flex-start' }}>
        <Card variant="outlined" sx={{ flex: 1, width: '100%' }}>
          <CardContent>
            <Typography variant="h6" component="h2" sx={{ mb: 2 }}>Details</Typography>
            <Box
              component="form"
              onSubmit={save}
              sx={{ display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr', md: 'repeat(2, minmax(0, 1fr))' } }}
            >
              {FIELDS.map(([key, label, type]) => (
                <TextField key={key} label={label} type={type} value={form[key]} onChange={(ev) => setForm({ ...form, [key]: ev.target.value })} />
              ))}
              <TextField
                label="Lineup (comma separated)"
                value={form.lineup}
                onChange={(ev) => setForm({ ...form, lineup: ev.target.value })}
                sx={{ gridColumn: '1 / -1' }}
              />
              <Box sx={{ gridColumn: '1 / -1' }}>
                <Button type="submit" variant="contained" disabled={busy}>Save details</Button>
              </Box>
            </Box>
          </CardContent>
        </Card>
        <Card variant="outlined" sx={{ width: { xs: '100%', lg: 320 } }}>
          <CardContent>
            <Typography variant="h6" component="h2" sx={{ mb: 2 }}>Capacity</Typography>
            <Stack component="form" onSubmit={resize} spacing={2}>
              <TextField
                label="Capacity"
                type="number"
                value={capacity}
                onChange={(ev) => setCapacity(ev.target.value)}
                slotProps={{ htmlInput: { min: 0 } }}
              />
              <Button type="submit" variant="outlined" disabled={busy}>Change capacity</Button>
            </Stack>
          </CardContent>
        </Card>
      </Stack>
    </PageContainer>
  );
}
