import type { Mock } from "vitest";
import { provideHttpClient, withXhr } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { getTranslocoTestingModule } from '../../../core/transloco/transloco-testing.module';
import { FamilyService } from '../../family/family.service';
import { TasksService } from '../tasks.service';
import { TaskFormComponent } from './task-form.component';
import type { Task } from '../tasks.models';
import { defaultRepeat } from './recurrence';

describe('TaskFormComponent points', () => {
    let fixture: ComponentFixture<TaskFormComponent>;
    let component: TaskFormComponent;
    let create: Mock;

    beforeEach(async () => {
        create = vi.fn().mockName('create').mockReturnValue(of({ id: 't1' }));
        const tasks = {
            categories: () => of({ categories: [] }),
            templates: () => of({ templates: [], next_cursor: null }),
            create,
        } as unknown as TasksService;

        await TestBed.configureTestingModule({
            imports: [TaskFormComponent, getTranslocoTestingModule()],
            providers: [
                provideRouter([]),
                provideHttpClient(withXhr()),
                provideHttpClientTesting(),
                { provide: TasksService, useValue: tasks },
                { provide: FamilyService, useValue: { listMembers: () => of({ members: [] }) } as unknown as FamilyService },
            ],
        }).compileComponents();

        vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
        fixture = TestBed.createComponent(TaskFormComponent);
        component = fixture.componentInstance;
        fixture.detectChanges();
        await fixture.whenStable();
        fixture.detectChanges();
    });

    function pointsInput(): HTMLInputElement {
        return fixture.nativeElement.querySelector('input[formcontrolname="points"]') as HTMLInputElement;
    }

    it('starts at 0 instead of a placeholder', () => {
        expect(component.f.points.value).toBe(0);
        expect(pointsInput().value).toBe('0');
        expect(pointsInput().placeholder).toBe('');
    });

    it('labels the date and defaults a new task to one day of grace', () => {
        expect(fixture.nativeElement.querySelector('label[for="task-date"]').textContent).toContain('From date');
        expect(component.f.expires_value.value).toBe(1);
        expect(component.f.expires_unit.value).toBe('days');
        component.f.title.setValue('Make bed');
        component.f.assignees.setValue(['k1']);
        component.save();
        expect(create).toHaveBeenCalledWith(expect.objectContaining({ expires_after_minutes: 1440 }));
    });

    it('sends end of day without a duration and preserves it when editing', async () => {
        component.f.title.setValue('Make bed');
        component.f.assignees.setValue(['k1']);
        component.f.expiry_mode.setValue('end_of_day');
        component.save();
        expect(create).toHaveBeenCalledWith(expect.objectContaining({ expiry_mode: 'end_of_day', expires_after_minutes: null }));
        editTask(null);
        component.f.expiry_mode.setValue('end_of_day');
        const update = vi.fn().mockReturnValue(of({}));
        Object.assign(TestBed.inject(TasksService), { update });
        await expect(component.saveChanges()).resolves.toBe(true);
        expect(update).toHaveBeenCalledWith('t1', expect.objectContaining({ expiry_mode: 'end_of_day', expires_after_minutes: null }), 3, undefined);
    });

    function editTask(rule: string | null, expiry: number | null = null): void {
        Object.defineProperty(component, 'editing', { value: true, configurable: true });
        const task: Task = {
            id: 't1', version: 3, title: 'Feed the cat', repeats: rule !== null, recurrence_rule: rule,
            description: null, category_id: null, template_id: null, part_of_day: 'anytime',
            priority: 'normal', due_date: '2026-11-02', start_time: null, due_time: null,
            due_at: '2026-11-02T23:59:59Z', expires_at: null, archived: false,
            reminder_minutes_before: null, late_points_percent: null, points: 5,
            approval_required: true, expires_after_minutes: expiry, penalty_unit: null, penalty_value: null,
            checklist: [], assignees: [{ member_id: 'm1', status: 'to_do' }], assignee_ids: ['m1'],
        };
        component.task.set(task);
        (component as unknown as { fillFromTask: (t: Task) => void }).fillFromTask(task);
        fixture.detectChanges();
    }

    it('shows and preloads the repeat builder on edit without imposing the new expiry default', () => {
        editTask('FREQ=DAILY;INTERVAL=2');
        expect(fixture.nativeElement.querySelector('app-repeat-builder')).not.toBeNull();
        expect(component.repeat().freq).toBe('daily');
        expect(component.repeat().interval).toBe(2);
        expect(component.f.expires_value.value).toBeNull();
        expect(component.scheduleChanged()).toBe(false);
    });

    it('saves repeat changes for this and future copies without offering a misleading scope choice', async () => {
        editTask('FREQ=DAILY;INTERVAL=2');
        const update = vi.fn().mockReturnValue(of({}));
        Object.assign(TestBed.inject(TasksService), { update });
        component.repeat.update((repeat) => ({ ...repeat, interval: 3 }));
        await expect(component.saveChanges()).resolves.toBe(true);
        expect(component.scopePrompt()).toBe(false);
        expect(update).toHaveBeenCalledWith('t1', expect.objectContaining({
            recurrence_rule: 'FREQ=DAILY;INTERVAL=3',
        }), 3, 'future');
    });

    it('uses the new From date when rescheduling an existing repeat', async () => {
        editTask('FREQ=DAILY');
        const update = vi.fn().mockReturnValue(of({}));
        Object.assign(TestBed.inject(TasksService), { update });
        component.f.due_date.setValue('2026-11-04');
        fixture.detectChanges();
        await expect(component.saveChanges()).resolves.toBe(true);
        expect(update).toHaveBeenCalledWith('t1', expect.objectContaining({
            due_date: '2026-11-04', recurrence_rule: 'FREQ=DAILY;INTERVAL=1',
        }), 3, 'future');
    });

    it('can stop a repeat or add one to a one-off', async () => {
        editTask('FREQ=DAILY');
        const update = vi.fn().mockReturnValue(of({}));
        Object.assign(TestBed.inject(TasksService), { update });
        component.repeat.set(defaultRepeat('2026-11-02'));
        await expect(component.saveChanges()).resolves.toBe(true);
        expect(update).toHaveBeenLastCalledWith('t1', expect.objectContaining({ recurrence_rule: null }), 3, 'future');
        editTask(null);
        component.repeat.update((repeat) => ({ ...repeat, freq: 'daily' }));
        await expect(component.saveChanges()).resolves.toBe(true);
        expect(update).toHaveBeenLastCalledWith('t1', expect.objectContaining({ recurrence_rule: 'FREQ=DAILY;INTERVAL=1' }), 3, undefined);
    });

    it('blocks invalid repeat settings on edit', async () => {
        editTask('FREQ=DAILY');
        const update = vi.fn();
        Object.assign(TestBed.inject(TasksService), { update });
        component.repeat.update((repeat) => ({ ...repeat, interval: 0 }));
        await expect(component.saveChanges()).resolves.toBe(false);
        expect(update).not.toHaveBeenCalled();
        expect(component.saveError()).toBe('tasks.repeat.problem.interval');
    });

    it('asks which copies to change before saving a repeating task', async () => {
        const update = vi.fn().mockReturnValue(of({}));
        (TestBed.inject(TasksService) as unknown as { update: typeof update }).update = update;
        component.task.set({ id: 't1', version: 3, repeats: true, title: 'Feed the cat', checklist: [], assignees: [] } as unknown as Task);
        const saving = (component as unknown as { saveEdit: () => Promise<boolean> }).saveEdit();
        expect(component.scopePrompt()).toBe(true);
        expect(update).not.toHaveBeenCalled();
        component.settleScope('series');
        await expect(saving).resolves.toBe(true);
        expect(update).toHaveBeenCalledWith('t1', expect.any(Object), 3, 'series');
    });

    it('does not save a repeating task when the scope prompt is cancelled', async () => {
        const update = vi.fn().mockReturnValue(of({}));
        (TestBed.inject(TasksService) as unknown as { update: typeof update }).update = update;
        component.task.set({ id: 't1', version: 3, repeats: true, title: 'Feed the cat', checklist: [], assignees: [] } as unknown as Task);
        const saving = (component as unknown as { saveEdit: () => Promise<boolean> }).saveEdit();
        component.settleScope(null);
        await expect(saving).resolves.toBe(false);
        expect(update).not.toHaveBeenCalled();
    });

    it('opens the scope popup when a repeating task is saved from the form', async () => {
        Object.defineProperty(component, 'editing', { value: true });
        const update = vi.fn().mockReturnValue(of({}));
        (TestBed.inject(TasksService) as unknown as { update: typeof update }).update = update;
        const task = {
            id: 't1',
            version: 3,
            repeats: true,
            title: 'Feed the cat',
            description: null,
            category_id: null,
            due_date: '2026-11-02',
            due_time: null,
            start_time: null,
            priority: 'normal',
            part_of_day: null,
            points: 5,
            reminder_minutes: null,
            expires_after_minutes: null,
            penalty_unit: null,
            penalty_value: null,
            checklist: [],
            assignees: [{ member_id: 'm1', status: 'to_do' }],
        } as unknown as Task;
        component.task.set(task);
        (component as unknown as { fillFromTask: (t: unknown) => void }).fillFromTask(task);
        component.save();
        await fixture.whenStable();
        expect(component.saveError()).toBeNull();
        expect(component.scopePrompt()).toBe(true);
        expect(update).not.toHaveBeenCalled();
        component.settleScope(null);
    });

    it('preselects the assignees when editing an assigned task', () => {
        const task = {
            id: 't1',
            title: 'Feed the cat',
            due_date: '2026-11-02',
            priority: 'normal',
            points: 5,
            checklist: [],
            assignees: [{ member_id: 'm1' }, { member_id: 'm2' }],
        } as unknown;
        (component as unknown as { fillFromTask: (t: unknown) => void }).fillFromTask(task);
        expect(component.f.assignees.value).toEqual(['m1', 'm2']);
    });

    it('keeps saved checklist steps when an unrelated field is saved', () => {
        const task = {
            id: 't1',
            title: 'Feed the cat',
            due_date: '2026-11-02',
            priority: 'normal',
            points: 5,
            checklist: [{ id: 's1', text: 'Feed' }, { id: 's2', text: 'Water' }],
            assignees: [],
        } as unknown as Task;
        component.task.set(task);
        (component as unknown as { fillFromTask: (t: unknown) => void }).fillFromTask(task);
        expect(component.editItems()).toEqual([{ id: 's1', text: 'Feed' }, { id: 's2', text: 'Water' }]);
        const body = (component as unknown as { patchBody: () => { checklist?: unknown } }).patchBody();
        expect(body.checklist).toBeUndefined();
    });

    it('rejects an empty points value as required', () => {
        component.f.points.setValue(null);
        expect(component.f.points.hasError('required')).toBe(true);
    });

    it('rejects points above the maximum', () => {
        component.f.points.setValue(1001);
        expect(component.f.points.hasError('max')).toBe(true);
    });

    it('accepts 0 as a valid points value', () => {
        component.f.points.setValue(0);
        expect(component.f.points.valid).toBe(true);
    });

    it('blocks save and shows the field error when points are cleared', () => {
        component.f.title.setValue('Make bed');
        component.f.assignees.setValue(['k1']);
        component.f.points.setValue(null);
        component.save();
        fixture.detectChanges();
        expect(create).not.toHaveBeenCalled();
        expect(fixture.nativeElement.querySelector('input[formcontrolname="points"]').getAttribute('aria-invalid')).toBe('true');
    });

    it('adds to a numeric points value instead of joining digits', () => {
        component.f.points.setValue('2' as unknown as number);
        component.bumpPoints(1);
        expect(component.f.points.value).toBe(3);
    });

    it('sends 0 points when the value is 0', () => {
        component.f.title.setValue('Make bed');
        component.f.assignees.setValue(['k1']);
        component.save();
        expect(create).toHaveBeenCalledWith(expect.objectContaining({ points: 0 }));
    });
});
