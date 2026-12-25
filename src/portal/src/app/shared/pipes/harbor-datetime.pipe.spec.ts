// Copyright Project Harbor Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
import { DatePipe } from '@angular/common';
import { DeFaultLang } from '../entities/shared.const';
import { HarborDatetimePipe } from './harbor-datetime.pipe';

describe('HarborDatetimePipe', () => {
    const pipe = new HarborDatetimePipe();

    it('renders the placeholder for unfinished executions and tasks', () => {
        expect(pipe.transform('0001-01-01T00:00:00Z', 'short')).toBe('-');
        expect(pipe.transform('0001-01-01T00:00:00.000Z')).toBe('-');
        expect(pipe.transform('1969-12-29T12:00:00+08:00')).toBe('-');
    });

    it('preserves the local cutoff for Date and millisecond values', () => {
        const cutoff = new Date(1970, 0, 1);
        expect(pipe.transform(cutoff)).toBe('-');
        expect(pipe.transform(-86400000)).toBe('-');
    });

    it('keeps empty values and valid timestamps on the DatePipe path', () => {
        spyOn(Storage.prototype, 'getItem').and.returnValue(null);
        const datePipe = new DatePipe(DeFaultLang);
        for (const value of [
            null,
            undefined,
            '',
            0,
            new Date(2024, 5, 1),
            1717200000000,
            '1717200000000',
            '2024-06-01T12:00:00+08:00',
        ]) {
            expect(pipe.transform(value, 'short')).toEqual(
                datePipe.transform(value, 'short')
            );
        }
    });

    it('create an instance', () => {
        expect(pipe).toBeTruthy();
    });
});
