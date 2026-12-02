import { useState } from 'react';
import type { Company } from '../features/access/desktop-model';
import type { PerformFn } from '../features/access/access-session';
import { collectorAPI } from '../platform/wails/collector';
import { Button } from '../shared/ui/Button';
import { Dialog } from '../shared/ui/Dialog';
import { CompanyLogin } from './company-login';

export function LoginDestination(p: {
  companies: Company[];
  busy: boolean;
  error: string;
  perform: PerformFn;
}) {
  const [open, setOpen] = useState(false);
  const [company, setCompany] = useState<Company>();
  return (
    <>
      <Button
        className="lg-btn"
        onClick={() => setOpen(true)}
        disabled={p.busy}
      >
        Escolher empresa
      </Button>
      {open && !company && (
        <Dialog
          title="Em qual empresa você quer entrar?"
          close={() => setOpen(false)}
        >
          {p.companies.map((entry) => (
            <Button key={entry.id} onClick={() => setCompany(entry)}>
              {entry.name}
            </Button>
          ))}
        </Dialog>
      )}
      {company && (
        <CompanyLogin
          key={company.id}
          company={company}
          account=""
          showDestination={false}
          busy={p.busy}
          error={p.error}
          close={() => {
            setOpen(false);
            setCompany(undefined);
          }}
          login={(id, name, password, remember) =>
            p.perform(
              () => collectorAPI.loginCompany(id, name, password, remember),
              undefined,
              true,
              'login',
            )
          }
        />
      )}
    </>
  );
}
