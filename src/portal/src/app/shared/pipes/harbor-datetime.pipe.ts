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
import { Pipe, PipeTransform } from '@angular/core';
import { DatePipe } from '@angular/common';
import {
    DatetimeRendering,
    DEFAULT_LANG_LOCALSTORAGE_KEY,
    DeFaultLang,
} from '../entities/shared.const';
import {
    getDatetimeRendering,
    isSupportedLanguage,
} from '../units/shared.utils';

const baseTimeLine = new Date(1970, 0, 1).getTime();

const formatTransformers: Record<
    DatetimeRendering,
    (format: string) => string
> = {
    'iso-8601': asISO8601,
    'locale-default': format => format,
} as const;

@Pipe({
    name: 'harborDatetime',
    pure: true,
    standalone: false,
})
export class HarborDatetimePipe implements PipeTransform {
    transform(value: any, format?: string): string {
        const timestamp =
            typeof value === 'string' && Number.isNaN(Number(value))
                ? Date.parse(value)
                : value;
        if (value && timestamp <= baseTimeLine) {
            // invalid date
            return '-';
        }
        const savedLang = localStorage.getItem(DEFAULT_LANG_LOCALSTORAGE_KEY);
        const lang = isSupportedLanguage(savedLang) ? savedLang : DeFaultLang;
        const formatTransformer = formatTransformers[getDatetimeRendering()];
        // default format medium
        return new DatePipe(lang).transform(
            value,
            formatTransformer(format ? format : 'medium')
        );
    }
}

function asISO8601<Format extends string>(format: Format) {
    switch (format) {
        // https://angular.io/api/common/DatePipe#pre-defined-format-options
        case 'short':
            return 'yyyy-MM-dd, HH:mm';
        case 'medium':
            return 'yyyy-MM-dd, HH:mm:ss';
        case 'long':
            return 'yyyy-MM-dd, HH:mm:ss z';
        case 'full':
            return 'EEEE yyyy-MM-dd, HH:mm:ss zzzz';
        case 'shortDate':
            return 'yyyy-MM-dd';
        case 'mediumDate':
            return 'yyyy-MM-dd';
        case 'longDate':
            return 'yyyy-MM-dd z';
        case 'fullDate':
            return 'EEEE yyyy-MM-dd zzzz';
        case 'shortTime':
            return 'HH:mm';
        case 'mediumTime':
            return 'HH:mm:ss';
        case 'longTime':
            return 'HH:mm:ss z';
        case 'fullTime':
            return 'HH:mm:ss zzzz';
        default:
            return format;
    }
}
