import {fireEvent, render, screen} from '@testing-library/react';
import {describe, expect, it} from 'vitest';
import {PlanEditor} from './PlanEditor';

function submittedReadings(container: HTMLElement): unknown {
  const input = container.querySelector<HTMLInputElement>(
    'input[name="readingsJSON"]',
  );
  return JSON.parse(input!.value);
}

describe('PlanEditor', () => {
  it('fills in missing ids and date types from draft readings', () => {
    const {container} = render(
      <PlanEditor
        initialTitle="Psalms"
        initialReadings={[
          {id: '', date: '2025-W03', content: 'Psalm 1'},
          {id: '7', date: 'January 2025', dateType: '', content: 'Psalm 2'},
          {id: '8', date: '2025-01-15', dateType: 'day', content: 'Psalm 3'},
        ]}
      />,
    );

    const readings = submittedReadings(container) as Array<{
      id: string;
      dateType: string;
    }>;
    expect(readings.map(r => r.dateType)).toEqual(['week', 'month', 'day']);
    expect(readings[0]!.id).not.toBe('');
    expect(readings[1]!.id).toBe('7');
  });

  it('labels the title input and leaves out empty readings', () => {
    const {container} = render(<PlanEditor />);

    fireEvent.change(screen.getByLabelText('Plan Title'), {
      target: {value: 'Gospels'},
    });
    fireEvent.click(screen.getByRole('button', {name: 'Add Reading'}));

    expect(screen.getAllByPlaceholderText('What to read...')).toHaveLength(2);
    expect(submittedReadings(container)).toEqual([]);
    expect(screen.getByRole('button', {name: 'Create Plan'})).toBeDisabled();
  });
});
