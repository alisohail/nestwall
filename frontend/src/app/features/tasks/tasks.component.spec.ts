import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { of } from 'rxjs';
import { AuthService } from '../../core/auth/auth.service';
import { getTranslocoTestingModule } from '../../core/transloco/transloco-testing.module';
import { FamilyService } from '../family/family.service';
import { TaskFormComponent } from './task-form/task-form.component';
import { TasksComponent } from './tasks.component';
import { TasksService } from './tasks.service';

describe('Parent task list', () => {
  it('shows inherited expiry and opens the rejected copy for editing', async () => {
    const task = {
      id: 't1', title: 'Make bed', member_id: 'm1', status: 'rejected', version: 3,
      due_date: '2026-10-09', due_at: '2026-10-09T17:00:00Z', priority: 'normal',
      expiry_mode: 'family', expires_after_minutes: null, expires_at: new Date(Date.now() + 3600000).toISOString(),
      assignee_ids: ['m1'], assignees: [{ member_id: 'm1', status: 'rejected' }],
      points: 5, approval_required: true, penalty_value: null,
    };
    const get = vi.fn().mockReturnValue(of(task));
    const update = vi.fn().mockReturnValue(of(task));
    TestBed.configureTestingModule({
      imports: [getTranslocoTestingModule()],
      providers: [
        provideRouter([
          { path: 'tasks', component: TasksComponent },
          { path: 'tasks/:id/edit', component: TaskFormComponent },
        ]),
        { provide: AuthService, useValue: {
          currentUser: () => null, loadPermissions: () => of([]), can: (key: string) => key === 'tasks.manage',
        } },
        { provide: FamilyService, useValue: { listMembers: () => of({ members: [] }) } },
        { provide: TasksService, useValue: {
          list: () => of({ tasks: [task], next_cursor: null }), counts: () => of(null),
          categories: () => of({ categories: [] }), get, update,
        } },
      ],
    });
    const harness = await RouterTestingHarness.create('/tasks?tab=overdue');
    const row = harness.routeNativeElement!;
    expect(row.querySelector('[data-testid="task-expiry"]')?.textContent).toContain('Expires in 1 h');
    row.querySelector<HTMLAnchorElement>('[data-testid="task-edit"]')!.click();
    await harness.fixture.whenStable();
    harness.detectChanges();
    expect(get).toHaveBeenCalledWith('t1', 'm1');
    const form = harness.routeDebugElement!.componentInstance as TaskFormComponent;
    form.f.title.setValue('Make bed again');
    await expect(form.saveChanges()).resolves.toBe(true);
    expect(update).toHaveBeenCalledWith('t1', expect.objectContaining({
      title: 'Make bed again', expiry_mode: 'family', assignee_ids: ['m1'],
    }), 3, undefined);
  });
});
